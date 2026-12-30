# Sway on Debian 13, at 160% scale.
# image: https://cloud.debian.org/images/cloud/trixie/latest/debian-13-generic-arm64.qcow2
# image-amd64: https://cloud.debian.org/images/cloud/trixie/latest/debian-13-generic-amd64.qcow2
# parts: linux desktop debian desktop-debian tty wayland sway
# desktop: yes
export DEBIAN_FRONTEND=noninteractive
apt-get install -y -qq sway foot grim wtype wlr-randr xdg-desktop-portal-wlr
