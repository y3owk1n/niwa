# Budgie on Fedora 44. It runs on labwc.
# image: fedora-44
# parts: linux desktop fedora desktop-fedora tty autostart wayland
# desktop: yes
dnf install -y -q budgie-desktop budgie-session labwc wlr-randr gnome-text-editor
echo budgie-desktop > /etc/niwa/desktop
