# For full desktops, which run /etc/xdg/autostart.
mkdir -p /etc/xdg/autostart
cat > /etc/xdg/autostart/niwa-session.desktop <<'X'
[Desktop Entry]
Type=Application
Name=niwa-session
Exec=/usr/local/bin/niwa-session
X
