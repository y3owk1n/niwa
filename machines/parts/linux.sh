# What every Linux machine has.
mkdir -p /etc/niwa
echo uinput > /etc/modules-load.d/uinput.conf
echo 'KERNEL=="uinput", GROUP="input", MODE="0660"' > /etc/udev/rules.d/99-uinput.rules
usermod -aG input,video,render lab
cat > /usr/local/bin/niwa-session <<'X'
#!/bin/sh
# The desktop runs this once it is up. A machine can add /etc/niwa/start.
[ ! -x /etc/niwa/start ] || /etc/niwa/start
# Browsers only join accessibility if it is on when they start.
busctl --user set-property org.a11y.Bus /org/a11y/bus org.a11y.Status IsEnabled b true
export -p > /tmp/session.env
X
chmod 755 /usr/local/bin/niwa-session
