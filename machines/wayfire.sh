# Wayfire on Fedora 44.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty wayland
# desktop: yes
dnf install -y -q wayfire wlr-randr foot grim wtype mousepad
echo wayfire > /etc/niwa/desktop
mkdir -p /home/lab/.config
cat > /home/lab/.config/wayfire.ini <<'X'
[core]
plugins = autostart place move resize command wm-actions
[autostart]
autostart_wf_shell = false
niwa = niwa-session
X
# Wayfire returns to its config when a monitor comes or goes, so this writes the config too.
cat > /etc/niwa/screen <<'X'
#!/bin/sh
o=${4:-Virtual-1} ini=~/.config/wayfire.ini
rest=$(awk -v o="[output:$o]" '/^\[/{skip = $0 == o} !skip' $ini)
cat > $ini <<E
$rest
[output:$o]
custom_mode = $(/etc/niwa/timings "$1" "$2")
mode = $1x$2
scale = $3
E
wlr-randr --output "$o" --custom-mode "$1x$2" --scale "$3"
X
