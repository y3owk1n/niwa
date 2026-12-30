# COSMIC on Fedora 44.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty autostart wayland no-pointer
# desktop: yes
dnf install -y -q cosmic-session cosmic-comp cosmic-panel cosmic-files cosmic-edit cosmic-randr xdg-desktop-portal-cosmic
echo cosmic > /etc/niwa/desktop
cat > /etc/niwa/screen <<'X'
#!/bin/sh
o=${4:-Virtual-1}
sizes=$(sort -uV /sys/class/drm/card*-$o/modes)
[ -z "$sizes" ] || echo "$sizes" | grep -qx "$1x$2" || { echo "COSMIC takes only these sizes: "$sizes >&2; exit 1; }
cosmic-randr mode "$o" "$1" "$2" --scale "$3"
X
# COSMIC draws each monitor in a thread of its own, and Mesa's software renderer
# crashes when one starts to draw before another is done. On one processor, with this
# policy, a thread keeps running until it waits for something, or for 100 ms. With no
# limit, a thread that waits for another in a loop would stop COSMIC forever.
cat > /usr/local/bin/cosmic-comp <<'X'
#!/bin/sh
sudo chrt --rr --pid 1 $$
export XCURSOR_THEME=niwa
exec taskset -c 0 /usr/bin/cosmic-comp "$@"
X
# The main thread answers the programs, so it goes before those that draw. They start with
# its priority, so it steps back while a monitor comes.
mv /etc/niwa/monitors /etc/niwa/monitors-all
cat > /etc/niwa/monitors <<'X'
#!/bin/sh
main=$(pgrep -xo cosmic-comp)
sudo chrt --rr --pid 1 "$main"
/etc/niwa/monitors-all "$@"
status=$?
sudo chrt --rr --pid 2 "$main"
exit $status
X
echo 'sudo chrt --rr --pid 2 "$(pgrep -xo cosmic-comp)"' >> /etc/niwa/start
chmod 755 /usr/local/bin/cosmic-comp /etc/niwa/monitors
# Without a GPU, the blur behind the panel only takes time.
for theme in Dark Light; do
  d=/home/lab/.config/cosmic/com.system76.CosmicTheme.$theme/v2
  mkdir -p $d
  for part in panel applets windows system_interface; do echo false > $d/frosted_$part; done
done
# The tablet covers only the monitor that has the pointer. This moves the pointer to
# monitor $1, with a mouse that exists for a moment.
cat > /etc/niwa/point <<'X'
#!/usr/bin/python3
import fcntl, os, struct, sys, time
REL, X, Y, KEY, LEFT = 2, 0, 1, 1, 0x110
fd = os.open("/dev/uinput", os.O_WRONLY)
for request, value in ((0x40045564, REL), (0x40045566, X), (0x40045566, Y), (0x40045564, KEY), (0x40045565, LEFT)):
    fcntl.ioctl(fd, request, value)
os.write(fd, struct.pack("80sHHHHi", b"niwa mouse", 3, 1, 1, 1, 0) + bytes(4 * 64 * 4))
fcntl.ioctl(fd, 0x5501)
time.sleep(0.4)  # until the desktop has seen it
for _ in range(60):
    for kind, code, value in ((REL, X, 100 if sys.argv[1] == "2" else -100), (0, 0, 0)):
        os.write(fd, struct.pack("llHHi", 0, 0, kind, code, value))
    time.sleep(0.005)
time.sleep(0.1)
X
chmod 755 /etc/niwa/point
install -D -o lab -g lab /dev/null /home/lab/.config/cosmic-initial-setup-done # no welcome window
chown -R lab:lab /home/lab/.config
