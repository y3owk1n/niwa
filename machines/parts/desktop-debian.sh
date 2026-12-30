# Browsers and libraries for testing desktop apps.
export DEBIAN_FRONTEND=noninteractive
browsers="chromium firefox-esr"
if grep -q '^ID=ubuntu' /etc/os-release; then # Ubuntu's own browsers are snaps, which cannot read /opt
  curl -fsSL https://packages.mozilla.org/apt/repo-signing-key.gpg -o /etc/apt/keyrings/mozilla.asc
  echo 'deb [signed-by=/etc/apt/keyrings/mozilla.asc] https://packages.mozilla.org/apt mozilla main' > /etc/apt/sources.list.d/mozilla.list
  printf 'Package: *\nPin: origin packages.mozilla.org\nPin-Priority: 1000\n' > /etc/apt/preferences.d/mozilla
  apt-get update -qq
  browsers=firefox
else
  ln -s firefox-esr /usr/bin/firefox
fi
apt-get install -y -qq $browsers at-spi2-core dbus-user-session dbus-x11 libei1 liboeffis1 libpipewire-0.3-0 \
  libxtst6 libxrandr2 libcairo2 libfontconfig1 fonts-dejavu-core fonts-noto-cjk jq mousepad wayland-utils wl-clipboard xclip
