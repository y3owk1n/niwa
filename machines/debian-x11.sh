# X11 with Openbox on Debian 13, at 160% scale.
# image: https://cloud.debian.org/images/cloud/trixie/latest/debian-13-generic-arm64.qcow2
# image-amd64: https://cloud.debian.org/images/cloud/trixie/latest/debian-13-generic-amd64.qcow2
# parts: linux desktop debian desktop-debian tty x11
# desktop: yes
export DEBIAN_FRONTEND=noninteractive
apt-get install -y -qq xserver-xorg-core xserver-xorg-input-libinput xinit x11-xserver-utils x11-utils openbox xdotool
sed -i 's,<monitor>Primary<,<monitor>Mouse<,' /etc/xdg/openbox/rc.xml # a new window opens where the pointer is
