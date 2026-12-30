# X11 with Openbox on Ubuntu 26.04, at 160% scale.
# image: ubuntu-26.04
# parts: linux desktop debian desktop-debian tty x11
# desktop: yes
export DEBIAN_FRONTEND=noninteractive
apt-get install -y -qq xserver-xorg-core xserver-xorg-input-libinput xinit x11-xserver-utils x11-utils openbox xdotool
sed -i 's,<monitor>Primary<,<monitor>Mouse<,' /etc/xdg/openbox/rc.xml # a new window opens where the pointer is
