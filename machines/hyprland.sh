# Hyprland on Debian unstable, at 160% scale.
# image: https://cloud.debian.org/images/cloud/sid/daily/latest/debian-sid-generic-arm64-daily.qcow2
# The generic image, because the kernel of the genericcloud one has no graphics drivers.
# parts: linux
# desktop: yes
export DEBIAN_FRONTEND=noninteractive
[ -z "${NIWA_DEBIAN_MIRROR:-}" ] || echo "$NIWA_DEBIAN_MIRROR" > /etc/apt/mirrors/debian.list
apt-get update -qq
apt-get install -y -qq hyprland foot grim wtype chromium firefox mousepad at-spi2-core dbus-user-session \
  libei1 liboeffis1 libpipewire-0.3-0t64 libxtst6 libcairo2 libfontconfig1 fonts-dejavu-core fonts-noto-cjk jq xdg-desktop-portal-hyprland
mkdir -p /etc/systemd/system/getty@tty1.service.d
cat > /etc/systemd/system/getty@tty1.service.d/autologin.conf <<'X'
[Service]
ExecStart=
ExecStart=-/sbin/agetty --autologin lab --noclear %I $TERM
X
echo '[ "$(tty)" = /dev/tty1 ] && exec Hyprland > /tmp/desktop.log 2>&1' > /home/lab/.bash_profile
mkdir -p /home/lab/.config/hypr
cat > /home/lab/.config/hypr/hyprland.lua <<'X'
hl.monitor({ output = "", mode = "1920x1200@60", position = "0x0", scale = 1.6 })
hl.config({
  misc = { disable_hyprland_logo = true, disable_splash_rendering = true },
  animations = { enabled = false },
})
hl.on("hyprland.start", function() hl.exec_cmd("niwa-session") end)
X
mkdir -p /var/lib/systemd/linger && touch /var/lib/systemd/linger/lab # start the user's bus at boot
cat > /etc/niwa/start <<'X'
#!/bin/sh
# Without these the desktop portal cannot start, and an app that asks it waits
# for a timeout.
dbus-update-activation-environment --systemd WAYLAND_DISPLAY DISPLAY XDG_CURRENT_DESKTOP HYPRLAND_INSTANCE_SIGNATURE
X
chmod 755 /etc/niwa/start
chown -R lab:lab /home/lab
