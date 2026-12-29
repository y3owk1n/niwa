# For desktops without a login screen. Logs in on the first console and starts
# the desktop whose session file /etc/niwa/desktop names. It can have a command instead.
mkdir -p /etc/systemd/system/getty@tty1.service.d /var/lib/systemd/linger
cat > /etc/systemd/system/getty@tty1.service.d/autologin.conf <<'E'
[Service]
ExecStart=
ExecStart=-/sbin/agetty --autologin lab --noclear %I $TERM
E
touch /var/lib/systemd/linger/lab # start the user's bus at boot
# Some sessions start a login shell themselves, so this runs once only.
cat > /home/lab/.bash_profile <<'E'
[ "$(tty)" = /dev/tty1 ] && [ -z "$NIWA_STARTED" ] && NIWA_STARTED=1 exec niwa-desktop > /tmp/desktop.log 2>&1
E
cat > /usr/local/bin/niwa-desktop <<'E'
#!/bin/sh
name=$(cat /etc/niwa/desktop) command=$name type=wayland
for file in "/usr/share/wayland-sessions/$name.desktop" "/usr/share/xsessions/$name.desktop"; do
  [ -f "$file" ] || continue
  command=$(sed -n 's/^Exec=//p' "$file" | head -1)
  desktop=$(sed -n 's/^DesktopNames=//p' "$file" | head -1 | sed 's/;$//; s/;/:/g')
  case $file in /usr/share/xsessions/*) type=x11 command="startx /usr/local/bin/niwa-x11 $command -- vt1" ;; esac
  break
done
# With threads, Mesa can still be drawing when the kernel copies the screen to QEMU.
export LP_NUM_THREADS=0
export XDG_SESSION_TYPE=$type XDG_CURRENT_DESKTOP="${desktop:-${name%% *}}"
exec $command
E
chmod 755 /usr/local/bin/niwa-desktop
chown lab:lab /home/lab/.bash_profile
