# scroll on Fedora 44, at 160% scale.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty terra wayland
# desktop: yes
dnf install -y -q scroll wlr-randr foot grim wtype mousepad
echo scroll > /etc/niwa/desktop
mkdir -p /home/lab/.config/scroll
cat > /home/lab/.config/scroll/config <<'X'
exec niwa-session
X
chown -R lab:lab /home/lab/.config
