# KDE Plasma.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora autostart
# desktop: yes
dnf install -y -q plasma-desktop plasma-workspace kwin kscreen sddm sddm-wayland-plasma kwrite dolphin xdg-desktop-portal-kde
dnf remove -y -q plasma-welcome || true
cat > /etc/niwa/start <<'X'
#!/bin/sh
/etc/niwa/screen 1920 1200 1
X
cat > /etc/niwa/screen <<'X'
#!/bin/sh
# kscreen-doctor succeeds when it has no such mode, so look the mode up first.
o=${4:-Virtual-1}
find_mode() {
  mode=$(kscreen-doctor -o | sed 's/\x1b\[[0-9;]*m//g' | awk -v o="$o" '/^Output:/{on = $3 == o} on && /Modes:/' | grep -oEm1 "[0-9]+:$1x$2@" | head -n1)
  [ -n "$mode" ]
}
find_mode "$1" "$2" || {
  kscreen-doctor "output.$o.addCustomMode.$1.$2.60000.reduced"
  for _ in $(seq 20); do find_mode "$1" "$2" && break; sleep 0.1; done
}
[ -n "$mode" ] || { echo "KDE does not take $1x$2, use a width that is a multiple of 8, such as $(($1 / 8 * 8))x$2" >&2; exit 1; }
kscreen-doctor "output.$o.mode.${mode%%:*}" "output.$o.scale.$3" && /etc/niwa/place
X
# Puts the second monitor right of the first. Some desktops leave a gap, or swap them.
cat > /etc/niwa/place <<'X'
#!/bin/sh
set -- $(/etc/niwa/layout)
[ -z "$5" ] || [ "$1 $2 $5 $6" = "0 0 $3 0" ] || kscreen-doctor output.Virtual-1.position.0,0 "output.Virtual-2.position.$3,0"
X
chmod 755 /etc/niwa/start /etc/niwa/screen /etc/niwa/place
mkdir -p /etc/sddm.conf.d
printf '[Autologin]\nUser=lab\nSession=plasma\n' > /etc/sddm.conf.d/niwa.conf
printf '[Daemon]\nAutolock=false\nLockOnResume=false\n' > /etc/xdg/kscreenlockerrc
systemctl set-default graphical.target
systemctl enable sddm
