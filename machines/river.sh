# River on Fedora 44, at 160% scale.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty wayland
# desktop: yes
dnf install -y -q river-classic wlr-randr foot grim wtype mousepad
echo river > /etc/niwa/desktop
mkdir -p /home/lab/.config/river
cat > /home/lab/.config/river/init <<'X'
#!/bin/sh
riverctl default-layout rivertile
rivertile -view-padding 6 -outer-padding 6 &
riverctl spawn niwa-session
X
chown -R lab:lab /home/lab/.config
chmod 755 /home/lab/.config/river/init
