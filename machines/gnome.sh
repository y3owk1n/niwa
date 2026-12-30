# GNOME.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora autostart
# desktop: yes
dnf install -y -q gnome-shell gnome-session-wayland-session gdm gnome-text-editor nautilus xdg-desktop-portal-gnome
cat > /etc/niwa/start <<'X'
#!/bin/sh
# GNOME ignores all input if the overview closes during the login animation.
sleep 3
busctl --user set-property org.gnome.Shell /org/gnome/Shell org.gnome.Shell OverviewActive b false
X
cat > /etc/niwa/screen <<'X'
#!/bin/sh
# gdctl sets every monitor at once, so the other one gets what it has now.
want=${4:-Virtual-1} now=$(gdctl show --modes)
echo "$now" | grep -q "Monitor $want " || { echo "$want is off" >&2; exit 1; }
for o in Virtual-1 Virtual-2; do
  echo "$now" | grep -q "Monitor $o " || continue
  modes=$(echo "$now" | awk -v o="Monitor $o " '/──Monitor /{on = index($0, o)} on' | grep -oE '[0-9]+x[0-9]+@[0-9.]+')
  if [ $o = "$want" ]; then
    mode=$(echo "$modes" | grep -m1 "^$1x$2@") scale=$3
    [ -n "$mode" ] || { echo "GNOME takes only these sizes: $(echo "$modes" | cut -d@ -f1 | sort -uV | xargs)" >&2; exit 1; }
  else
    mode=$(gdctl show | awk -v o="Monitor $o " '/──Monitor /{on = index($0, o)} on' | grep -oEm1 '[0-9]+x[0-9]+@[0-9.]+')
    scale=$(gdctl show | awk -v o="──$o " '/──Scale: /{s = $NF} /Logical/{l = 1} l && index($0, o){print s; exit}')
  fi
  if [ $o = Virtual-1 ]; then place=--primary; else place="--right-of Virtual-1"; fi
  args="$args --logical-monitor $place --scale $scale --monitor $o --mode $mode"
done
exec gdctl set --layout-mode logical $args
X
chmod 755 /etc/niwa/start /etc/niwa/screen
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
