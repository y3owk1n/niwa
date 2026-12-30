# Umbriel on Fedora 44, at 160% scale.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty terra wayland
# desktop: yes
dnf install -y -q umbriel wlr-randr foot grim wtype mousepad
echo umbriel > /etc/niwa/desktop
mkdir -p /home/lab/.config/umbriel
cat > /home/lab/.config/umbriel/config.toml <<'X'
[general]
autostart = ["niwa-session"]
show_cheatsheet = false # it covers the windows until the first click
X
chown -R lab:lab /home/lab/.config
