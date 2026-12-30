#!/bin/sh
# Builds QEMU for Linux as programs that need no library, with only what niwa uses.
# Runs as root in Alpine, whose C library allows that. Writes /out/qemu-ARCH.tar.gz.
# QEMU 9.2 to 11.1 cannot always load a machine that it saved.
set -eu
qemu=11.2.0 qemu_sha=baae6eac4a6dbeffaff194e23f0fe7f72514480071bb2d0f0e9b70c3b4aaded5
slirp=4.9.1 slirp_commit=9c744e1e52aa0d9646ed91d789d588696292c21e
arch=$(uname -m)

apk add -q build-base bash bison curl flex git linux-headers meson perl pkgconf py3-pip py3-setuptools py3-wheel python3 samurai \
  gettext-static glib-dev glib-static libffi-dev libpng-dev libpng-static libgcrypt-dev libgcrypt-static libgpg-error-static pcre2-dev pcre2-static \
  pixman-dev pixman-static zlib-dev zlib-static zstd-dev zstd-static
mkdir -p /build /out && cd /build

# Alpine has the network library only as a shared one.
git clone -q --depth 1 -b v$slirp https://gitlab.freedesktop.org/slirp/libslirp.git
[ "$(git -C libslirp rev-parse HEAD)" = $slirp_commit ] || { echo "libslirp $slirp is another commit" >&2; exit 1; }
(cd libslirp && meson setup b --default-library static --prefix /usr/local --libdir lib && ninja -C b install)

curl -sSfL --retry 3 -o qemu.tar.xz https://download.qemu.org/qemu-$qemu.tar.xz
echo "$qemu_sha  qemu.tar.xz" | sha256sum -c -
tar -xJf qemu.tar.xz && cd qemu-$qemu && mkdir b && cd b
PKG_CONFIG_PATH=/usr/local/lib/pkgconfig ../configure --static --prefix=/usr --target-list=$arch-softmmu --disable-docs \
  --without-default-features --enable-system --enable-tools --enable-hmp --enable-kvm --enable-fdt=internal \
  --enable-vnc --enable-gcrypt --enable-png --enable-pixman --enable-slirp --enable-zstd
ninja
DESTDIR=/build/all ninja install > /dev/null

# Lima looks for the firmware in share/qemu beside bin.
to=/build/qemu-$arch; mkdir -p $to/bin $to/share/qemu
cp /build/all/usr/bin/qemu-system-$arch /build/all/usr/bin/qemu-img $to/bin/ && strip $to/bin/*
cd /build/all/usr/share/qemu
cp -r edk2-$arch-code.fd efi-virtio.rom keymaps $to/share/qemu/
[ $arch != x86_64 ] || cp kvmvapic.bin $to/share/qemu/
cp /build/qemu-$qemu/COPYING $to/
tar -C /build -czf /out/qemu-$arch.tar.gz qemu-$arch
# The licenses ask for the sources too.
[ $arch != x86_64 ] || { cp /build/qemu.tar.xz /out/qemu-$qemu.tar.xz; git -C /build/libslirp archive --prefix=libslirp-$slirp/ -o /out/libslirp-$slirp.tar.gz HEAD; }
ls -la $to/bin /out
