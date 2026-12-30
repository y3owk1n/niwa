# Hyprland on Debian unstable.
# image: https://cloud.debian.org/images/cloud/sid/daily/latest/debian-sid-generic-arm64-daily.qcow2
# image-amd64: https://cloud.debian.org/images/cloud/sid/daily/latest/debian-sid-generic-amd64-daily.qcow2
# parts: linux desktop debian desktop-debian tty wayland
# desktop: yes
export DEBIAN_FRONTEND=noninteractive
apt-get install -y -qq hyprland foot grim wtype wlr-randr xdg-desktop-portal-hyprland
echo hyprland > /etc/niwa/desktop
mkdir -p /home/lab/.config/hypr
cat > /home/lab/.config/hypr/hyprland.lua <<'E'
hl.monitor({ output = "", mode = "preferred", position = "auto", scale = 1 })
for n = 1, 2 do pcall(dofile, "/home/lab/.config/hypr/Virtual-" .. n .. ".lua") end
hl.config({
  misc = { disable_hyprland_logo = true, disable_splash_rendering = true },
  animations = { enabled = false },
})
hl.on("hyprland.start", function() hl.exec_cmd("niwa-session") end)
E
# Hyprland returns to its config whenever a monitor comes or goes, so the size is in there.
cat > /etc/niwa/screen <<'E'
#!/bin/sh
o=${4:-Virtual-1}
[ $o = Virtual-1 ] && at=0x0 || at=auto
echo "hl.monitor({ output = '$o', mode = '$1x$2@60', position = '$at', scale = $3 })" > ~/.config/hypr/$o.lua
hyprctl reload > /dev/null
E
chown -R lab:lab /home/lab/.config
# The kernel hides the pointer of the graphics card from Hyprland, which then draws its
# own into the screen, over the text that a check reads. The old interface has no such rule.
sed -i '1i export AQ_NO_ATOMIC=1' /home/lab/.bash_profile
