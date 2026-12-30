# Sway on openSUSE Tumbleweed, at 160% scale.
# image: https://download.opensuse.org/ports/aarch64/tumbleweed/appliances/openSUSE-Tumbleweed-Minimal-VM.aarch64-Cloud.qcow2
# image-amd64: https://download.opensuse.org/tumbleweed/appliances/openSUSE-Tumbleweed-Minimal-VM.x86_64-Cloud.qcow2
# parts: linux desktop opensuse desktop-opensuse tty wayland sway
# desktop: yes
zypper -q -n install --no-recommends sway foot grim wtype wlr-randr xdg-desktop-portal-wlr
