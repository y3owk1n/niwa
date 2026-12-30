# niri on Fedora 44. It has one monitor.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty wayland no-pointer
# desktop: yes
dnf install -y -q niri cage xwayland-satellite wlr-randr foot grim wtype mousepad
# On a screen of its own, niri does not draw without a GPU. As a window it does, and
# cage shows that one window.
echo env XDG_CURRENT_DESKTOP=niri cage -d -- niri > /etc/niwa/desktop
cat > /etc/niwa/screen <<'E'
#!/bin/sh
WAYLAND_DISPLAY=wayland-0 wlr-randr --output Virtual-1 --custom-mode "$1x$2"
niri msg output winit scale "$3"
E
printf '#!/bin/sh\n[ "$1" = 1 ] || { echo "niri has one monitor here" >&2; exit 1; }\n' > /etc/niwa/monitors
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
chown -R lab:lab /home/lab/.config
