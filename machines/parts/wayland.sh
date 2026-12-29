# For compositors that leave the setup of the session to the user.
cat > /etc/niwa/start <<'E'
#!/bin/sh
# Without these the desktop portal cannot start, and an app that asks it waits
# for a timeout.
dbus-update-activation-environment --systemd WAYLAND_DISPLAY DISPLAY XDG_CURRENT_DESKTOP XDG_SESSION_TYPE SWAYSOCK HYPRLAND_INSTANCE_SIGNATURE
/etc/niwa/screen 1920 1200 1.6
E
# A machine can write its own one over this.
cat > /etc/niwa/screen <<'E'
#!/bin/sh
wlr-randr --output "${4:-Virtual-1}" --custom-mode "$1x$2" --scale "$3"
E
chmod 755 /etc/niwa/start /etc/niwa/screen
