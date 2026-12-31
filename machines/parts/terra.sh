# Terra has compositors that Fedora does not. It has one server, so there is no faster one
# to turn to.
cat > /etc/yum.repos.d/terra.repo <<'E'
[terra]
name=Terra
baseurl=https://repos.fyralabs.com/terra44
gpgkey=https://repos.fyralabs.com/terra44/key.asc
gpgcheck=1
minrate=1k
E
