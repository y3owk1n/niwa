# For X11 window managers. startx runs this with the command of the manager.
cat > /usr/local/bin/niwa-x11 <<'E'
#!/bin/sh
(until xprop -root _NET_SUPPORTED | grep -q _NET_ACTIVE_WINDOW; do sleep 0.1; done; niwa-session) &
exec "$@"
E
cat > /etc/niwa/start <<'E'
#!/bin/sh
dbus-update-activation-environment --systemd DISPLAY XAUTHORITY XDG_CURRENT_DESKTOP XDG_SESSION_TYPE
/etc/niwa/screen 1920 1200 1
E
cat > /etc/niwa/screen <<'E'
#!/bin/sh
# X11 has no scale of its own. Programs read it from Xft.dpi when they start.
output=${4:-Virtual-1}
xrandr --output "$output" --mode "$1x$2" 2> /dev/null || {
  # A size that the monitor does not list needs all its timings.
  xrandr --newmode "$1x$2" $(awk -v w="$1" -v h="$2" 'BEGIN{
    printf "%.3f", (w + 160) * (h + 46) * 60 / 1000000
    print "", w, w + 48, w + 80, w + 160, h, h + 3, h + 9, h + 46, "+hsync -vsync"}') 2> /dev/null # the other monitor can have it
  xrandr --addmode "$output" "$1x$2" && xrandr --output "$output" --mode "$1x$2" || exit
}
/etc/niwa/place
echo "Xft.dpi: $(awk "BEGIN {print int(96 * $3)}")" | xrdb -merge
E
# Puts the second monitor right of the first, because they overlap when the first one grows.
cat > /etc/niwa/place <<'E'
#!/bin/sh
[ "$(/etc/niwa/layout | wc -l)" = 1 ] || xrandr --output Virtual-2 --right-of Virtual-1
E
chmod 755 /usr/local/bin/niwa-x11 /etc/niwa/start /etc/niwa/screen /etc/niwa/place
echo openbox > /etc/niwa/desktop
