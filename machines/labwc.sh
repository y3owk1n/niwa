# labwc on Fedora 44, at 160% scale.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty wayland
# desktop: yes
dnf install -y -q labwc wlr-randr foot grim wtype mousepad
echo labwc > /etc/niwa/desktop
mkdir -p /home/lab/.config/labwc
cat > /home/lab/.config/labwc/autostart <<'X'
niwa-session &
X
chown -R lab:lab /home/lab/.config
