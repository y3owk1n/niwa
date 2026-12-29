# GNOME, at 100% scale.
# image: fedora-44
# parts: linux fedora desktop-fedora autostart
# desktop: yes
dnf install -y -q gnome-shell gnome-session-wayland-session gdm gnome-text-editor nautilus xdg-desktop-portal-gnome
cat > /etc/niwa/start <<'X'
#!/bin/sh
# GNOME ignores all input if the overview closes during the login animation.
sleep 3
busctl --user set-property org.gnome.Shell /org/gnome/Shell org.gnome.Shell OverviewActive b false
X
chmod 755 /etc/niwa/start
cat > /etc/gdm/custom.conf <<'X'
[daemon]
AutomaticLoginEnable=True
AutomaticLogin=lab
InitialSetupEnable=False
X
mkdir -p /etc/dconf/profile /etc/dconf/db/local.d
printf 'user-db:user\nsystem-db:local\n' > /etc/dconf/profile/user
cat > /etc/dconf/db/local.d/00-niwa <<'X'
[org/gnome/shell]
welcome-dialog-last-shown-version='999'
[org/gnome/desktop/session]
idle-delay=uint32 0
[org/gnome/desktop/screensaver]
lock-enabled=false
X
dconf update
systemctl set-default graphical.target
systemctl enable gdm
