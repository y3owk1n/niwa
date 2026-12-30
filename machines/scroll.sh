# scroll on Fedora 44, at 160% scale.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty terra wayland
# desktop: yes
dnf install -y -q scroll wlr-randr foot grim wtype mousepad
echo scroll > /etc/niwa/desktop
# wlr-randr rounds the scale, and scroll shows an error about that.
cat > /etc/niwa/screen <<'X'
#!/bin/sh
scrollmsg -- output "${4:-Virtual-1}" mode --custom "$1x$2" scale "$3"
X
mkdir -p /home/lab/.config/scroll
cat > /home/lab/.config/scroll/config <<'X'
exec niwa-session
X
chown -R lab:lab /home/lab/.config
