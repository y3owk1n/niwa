# niri on Fedora 44.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty wayland no-pointer
# desktop: yes
# From its author, because Fedora is a release behind. It has one server, so there is no
# faster one to turn to.
dnf copr enable -y -q yalter/niri
echo minrate=1k >> /etc/yum.repos.d/*yalter:niri.repo
dnf install -y -q niri xwayland-satellite wlr-randr foot grim wtype mousepad
echo niri --session > /etc/niwa/desktop
# niri refuses to draw without a GPU, though it can. Mesa tells it with this name, so Mesa
# gets another one of the same length.
soft=EGL_MESA_device_software mesa=$(readlink -f /usr/lib64/libEGL_mesa.so.0)
grep -q $soft "$mesa" || { echo "Mesa names its software renderer in another way now" >&2; exit 1; }
sed -i "s/$soft/EGL_MESA_device_hardware/g" "$mesa"
# It also takes the node for 3D when there is one, and without a GPU nothing can draw there.
echo 'SUBSYSTEM=="drm", KERNEL=="renderD*", RUN+="/usr/bin/rm -f /dev/dri/%k"' > /etc/udev/rules.d/99-niwa-niri.rules
# niri ignores a size without a rate.
cat > /etc/niwa/screen <<'E'
#!/bin/sh
wlr-randr --output "${4:-Virtual-1}" --custom-mode "$1x$2@60" --scale "$3" && /etc/niwa/place
E
mkdir -p /home/lab/.config/niri
cat > /home/lab/.config/niri/config.kdl <<'X'
spawn-at-startup "/usr/local/bin/niwa-session"
hotkey-overlay {
    skip-at-startup
}
animations {
    off
}
cursor {
    xcursor-theme "niwa"
}
binds {
    Mod+Q { close-window; }
}
X
