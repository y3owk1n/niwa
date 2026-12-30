# X11 with Openbox on Fedora 44, at 160% scale.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty x11
# desktop: yes
dnf install -y -q xorg-x11-server-Xorg xorg-x11-drv-libinput xorg-x11-xinit xrandr xrdb xprop xdotool mousepad openbox
sed -i 's,<monitor>Primary<,<monitor>Mouse<,' /etc/xdg/openbox/rc.xml # a new window opens where the pointer is
