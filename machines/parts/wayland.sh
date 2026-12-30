# For compositors that leave the setup of the session to the user.
cat > /etc/niwa/start <<'E'
#!/bin/sh
# Without these the desktop portal cannot start, and an app that asks it waits
# for a timeout.
dbus-update-activation-environment --systemd WAYLAND_DISPLAY DISPLAY XDG_CURRENT_DESKTOP XDG_SESSION_TYPE SWAYSOCK HYPRLAND_INSTANCE_SIGNATURE
/etc/niwa/screen 1920 1200 1
E
# A machine can write its own one over this.
cat > /etc/niwa/screen <<'E'
#!/bin/sh
wlr-randr --output "${4:-Virtual-1}" --custom-mode "$1x$2" --scale "$3" && /etc/niwa/place
E
# Puts the second monitor right of the first. Some desktops leave a gap, or swap them.
cat > /etc/niwa/place <<'X'
#!/bin/sh
set -- $(/etc/niwa/layout)
[ -z "$5" ] || [ "$1 $2 $5 $6" = "0 0 $3 0" ] || wlr-randr --output Virtual-1 --pos 0,0 --output Virtual-2 --pos "$3,0"
X
chmod 755 /etc/niwa/start /etc/niwa/screen /etc/niwa/place
