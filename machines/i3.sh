# X11 with i3 on Fedora 44, at 160% scale.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty x11
# desktop: yes
dnf install -y -q xorg-x11-server-Xorg xorg-x11-drv-libinput xorg-x11-xinit xrandr xrdb xprop xdotool mousepad i3
echo i3 > /etc/niwa/desktop
mkdir -p /home/lab/.config/i3
echo 'font pango:DejaVu Sans 10' > /home/lab/.config/i3/config # without a config, i3 opens a wizard
chown -R lab:lab /home/lab/.config
