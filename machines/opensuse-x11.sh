# X11 with Openbox on openSUSE Tumbleweed, at 160% scale.
# image: https://download.opensuse.org/ports/aarch64/tumbleweed/appliances/openSUSE-Tumbleweed-Minimal-VM.aarch64-Cloud.qcow2
# image-amd64: https://download.opensuse.org/tumbleweed/appliances/openSUSE-Tumbleweed-Minimal-VM.x86_64-Cloud.qcow2
# parts: linux desktop opensuse desktop-opensuse tty x11
# desktop: yes
zypper -q -n install --no-recommends xorg-x11-server xf86-input-libinput xinit xrandr xrdb xprop openbox xdotool
sed -i 's,<monitor>Primary<,<monitor>Mouse<,' /etc/xdg/openbox/rc.xml # a new window opens where the pointer is
