# Sway on Ubuntu 26.04, at 160% scale.
# image: ubuntu-26.04
# parts: linux desktop debian desktop-debian tty wayland sway
# desktop: yes
export DEBIAN_FRONTEND=noninteractive
apt-get install -y -qq sway foot grim wtype wlr-randr xdg-desktop-portal-wlr
