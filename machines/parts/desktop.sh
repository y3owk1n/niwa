# What every machine with a desktop has.
# Turns the second monitor on or off, as if someone plugged a cable in. The rule
# tells the desktop, because the kernel does not when a program does this.
cat > /etc/niwa/monitors <<'X'
#!/bin/sh
state=on; [ "$1" = 2 ] || state=off
for c in /sys/class/drm/card*-Virtual-2; do echo $state | sudo tee "$c/status" > /dev/null; done
sudo udevadm trigger --action=change --subsystem-match=drm --sysname-match='card[0-9]'
[ -n "$WAYLAND_DISPLAY" ] || { sleep 0.5; xrandr --output Virtual-2 --auto --right-of Virtual-1; } # X11 leaves it off
[ "$1" = 2 ] && [ -x /etc/niwa/place ] || exit 0
for _ in $(seq 30); do [ "$(/etc/niwa/layout | wc -l)" = 2 ] && break; sleep 0.1; done
/etc/niwa/place
X
echo 'ACTION=="change", SUBSYSTEM=="drm", KERNEL=="card[0-9]*", ENV{HOTPLUG}="1"' > /etc/udev/rules.d/99-niwa-monitors.rules
# Prints X Y WIDTH HEIGHT of each monitor that is on, in the desktop's units.
cat > /etc/niwa/layout <<'X'
#!/bin/sh
if [ -n "$WAYLAND_DISPLAY" ]; then
  wayland-info -i zxdg_output_manager_v1 | tr -d ",'" | awk '/name: /{n=$2} /logical_x/{x=$2; y=$4} /logical_width/{print n, x, y, $2, $4}'
else
  xrandr | sed -nE 's/^(Virtual-[0-9]) connected (primary )?([0-9]+)x([0-9]+)\+([0-9]+)\+([0-9]+).*/\1 \5 \6 \3 \4/p'
fi | sort | cut -d' ' -f2-
X
# Prints the timings of the size $1 x $2, for a desktop that needs them when the monitor
# does not list the size.
cat > /etc/niwa/timings <<'X'
#!/bin/sh
awk -v w="$1" -v h="$2" 'BEGIN{
  printf "%.3f", (w + 160) * (h + 46) * 60 / 1000000
  print "", w, w + 48, w + 80, w + 160, h, h + 3, h + 9, h + 46, "+hsync -vsync"}'
X
chmod 755 /etc/niwa/monitors /etc/niwa/layout /etc/niwa/timings
# No welcome page over the page that a check opens, and no survey above it. Mozilla
# sends its surveys as remote improvements.
mkdir -p /etc/firefox/policies
echo '{"policies": {"SkipTermsOfUse": true, "OverrideFirstRunPage": "", "OverridePostUpdatePage": "", "DontCheckDefaultBrowser": true, "DisableTelemetry": true, "DisableRemoteImprovements": true}}' > /etc/firefox/policies/policies.json
