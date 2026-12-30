echo sway > /etc/niwa/desktop
# Through wlr-randr, Sway falls back to 1280x800 for a size that the monitor does not list.
cat > /etc/niwa/screen <<'X'
#!/bin/sh
swaymsg -q -- output "${4:-Virtual-1}" mode --custom "$1x$2" scale "$3" && /etc/niwa/place
X
mkdir -p /home/lab/.config/sway
echo 'exec niwa-session' > /home/lab/.config/sway/config
chown -R lab:lab /home/lab/.config
