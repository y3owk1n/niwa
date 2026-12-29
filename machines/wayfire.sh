# Wayfire on Fedora 44, at 160% scale.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty wayland
# desktop: yes
dnf install -y -q wayfire wlr-randr foot grim wtype mousepad
echo wayfire > /etc/niwa/desktop
mkdir -p /home/lab/.config/.
cat > /home/lab/.config/wayfire.ini <<'X'
[core]
plugins = autostart place move resize command wm-actions
[autostart]
autostart_wf_shell = false
niwa = niwa-session
X
chown -R lab:lab /home/lab/.config
