#!/bin/bash
# Fetches Lima, and QEMU as Homebrew's packages, into one folder. Homebrew itself is not needed.
# Every download is checked against its published sha256.
set -euo pipefail
dir=$1 lima=2.3.2
[ "$(uname -m)" = arm64 ] || { echo "setup supports Macs with Apple silicon" >&2; exit 1; }
[ ! -e "$dir/done-$lima" ] || { echo "already set up in $dir"; exit; }
mkdir -p "$dir/dl" "$dir/opt" "$dir/bin"; cd "$dir"

echo "fetching Lima $lima"
tgz=lima-$lima-Darwin-arm64.tar.gz url=https://github.com/lima-vm/lima/releases/download/v$lima
curl -sSfL -o "dl/$tgz" "$url/$tgz"
curl -sSfL "$url/SHA256SUMS" | grep " \*\{0,1\}$tgz\$" | (cd dl && shasum -a 256 -c - >/dev/null)
rm -rf lima; mkdir lima; tar -xzf "dl/$tgz" -C lima
ln -sf ../lima/bin/limactl bin/limactl

seen=" "; queue=(qemu)
while [ ${#queue[@]} -gt 0 ]; do
  f=${queue[0]}; queue=("${queue[@]:1}")
  case $seen in *" $f "*) continue ;; esac
  seen="$seen$f "
  curl -sSfL "https://formulae.brew.sh/api/formula/$f.json" -o "dl/$f.json"
  while read -r d; do [ -z "$d" ] || queue+=("$d"); done < <(python3 -c 'import json,sys; print("\n".join(json.load(open(sys.argv[1]))["dependencies"]))' "dl/$f.json")
done
echo "fetching QEMU"
get() {
  read -r url sum < <(python3 -c 'import json,sys
f=json.load(open(sys.argv[1]))["bottle"]["stable"]["files"]
b=next(f[k] for k in ("arm64_golden_gate","arm64_tahoe","arm64_sequoia","all") if k in f)
print(b["url"],b["sha256"])' "dl/$1.json")
  curl -sSfL -H 'Authorization: Bearer QQ==' -o "dl/$1.tgz" "$url"
  echo "$sum  dl/$1.tgz" | shasum -a 256 -c - >/dev/null
  rm -rf "dl/x-$1" "opt/$1"; mkdir "dl/x-$1"; tar -xzf "dl/$1.tgz" -C "dl/x-$1"
  mv dl/x-"$1"/*/* "opt/$1"
}
export -f get
printf '%s\n' $seen | xargs -P 8 -I{} bash -euo pipefail -c 'get {}'

# The packages name their libraries by placeholder. Point them at this folder.
find opt -type f \( -name '*.dylib' -o -perm -111 \) | while read -r m; do
  file -b "$m" | grep -q Mach-O || continue
  chmod u+w "$m"; args=()
  while read -r l; do
    n=$(sed -E "s|@@HOMEBREW_PREFIX@@/opt/|$dir/opt/|; s|@@HOMEBREW_CELLAR@@/([^/]+)/[^/]+/|$dir/opt/\1/|" <<<"$l")
    [ "$n" = "$l" ] || args+=(-change "$l" "$n")
  done < <(otool -L "$m" | tail -n +2 | awk '{print $1}')
  [ ${#args[@]} -eq 0 ] || install_name_tool "${args[@]}" "$m" 2>/dev/null
  codesign -f -s - "$m" 2>/dev/null
done
cat > dl/hv.plist <<'X'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>com.apple.security.hypervisor</key><true/></dict></plist>
X
for b in qemu-system-aarch64 qemu-system-x86_64 qemu-img; do ln -sf "../opt/qemu/bin/$b" "bin/$b"; done
ln -sfn opt/qemu/share share # Lima looks for the firmware beside bin
codesign -f -s - --entitlements dl/hv.plist opt/qemu/bin/qemu-system-* 2>/dev/null
bin/qemu-system-aarch64 --version | head -1
rm -rf dl; touch "done-$lima"
