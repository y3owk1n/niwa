# mango on Fedora 44, at 160% scale.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty terra wayland
# desktop: yes
dnf install -y -q mango wlr-randr foot grim wtype mousepad
echo mango > /etc/niwa/desktop
mkdir -p /home/lab/.config/mango
cat > /home/lab/.config/mango/config.conf <<'X'
exec_once=niwa-session
X
chown -R lab:lab /home/lab/.config
