# KDE Plasma, at 160% scale.
# image: fedora-44
# parts: linux fedora desktop-fedora autostart
# desktop: yes
dnf install -y -q plasma-desktop plasma-workspace kwin kscreen sddm sddm-wayland-plasma kwrite dolphin xdg-desktop-portal-kde
dnf remove -y -q plasma-welcome || true
cat > /etc/niwa/start <<'X'
#!/bin/sh
kscreen-doctor output.1.mode.1920x1200@60 output.1.scale.1.6
X
chmod 755 /etc/niwa/start
mkdir -p /etc/sddm.conf.d
printf '[Autologin]\nUser=lab\nSession=plasma\n' > /etc/sddm.conf.d/niwa.conf
printf '[Daemon]\nAutolock=false\nLockOnResume=false\n' > /etc/xdg/kscreenlockerrc
systemctl set-default graphical.target
systemctl enable sddm
