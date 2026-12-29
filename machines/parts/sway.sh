echo sway > /etc/niwa/desktop
mkdir -p /home/lab/.config/sway
echo 'exec niwa-session' > /home/lab/.config/sway/config
chown -R lab:lab /home/lab/.config
