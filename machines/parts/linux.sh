# What every Linux machine has.
mkdir -p /etc/niwa
echo uinput > /etc/modules-load.d/uinput.conf
echo 'KERNEL=="uinput", GROUP="input", MODE="0660"' > /etc/udev/rules.d/99-uinput.rules
usermod -aG input,video,render lab
cat > /usr/local/bin/niwa-session <<'X'
#!/bin/sh
# The desktop runs this once it is up. A machine can add /etc/niwa/start.
# A desktop that starts from a terminal login can be up before the user's bus.
until [ -S "$XDG_RUNTIME_DIR/bus" ]; do sleep 0.1; done
[ ! -x /etc/niwa/start ] || /etc/niwa/start
# Browsers only join accessibility if it is on when they start.
busctl --user set-property org.a11y.Bus /org/a11y/bus org.a11y.Status IsEnabled b true
# With these tokens, every app would open where this script was started.
unset XDG_ACTIVATION_TOKEN DESKTOP_STARTUP_ID HL_INITIAL_WORKSPACE_TOKEN
unset LP_NUM_THREADS # only for the desktop itself
export -p | grep -v ' PROFILEREAD=' > /tmp/session.env # openSUSE's is read-only
X
chmod 755 /usr/local/bin/niwa-session
