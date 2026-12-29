# For Debian and Ubuntu.
# cache: /var/cache/apt/archives
[ -z "${NIWA_DEBIAN_MIRROR:-}" ] || [ ! -f /etc/apt/mirrors/debian.list ] || echo "$NIWA_DEBIAN_MIRROR" > /etc/apt/mirrors/debian.list
# Security updates have their own list. Not every server has them, so Debian's stays as the second one.
security=/etc/apt/mirrors/debian-security.list
[ -z "${NIWA_DEBIAN_MIRROR:-}" ] || [ ! -f $security ] || sed -i "s|\$|\tpriority:2|; 1i ${NIWA_DEBIAN_MIRROR%/}-security\tpriority:1" $security
[ -z "${NIWA_UBUNTU_MIRROR:-}" ] || [ ! -f /etc/apt/sources.list.d/ubuntu.sources ] || sed -i "s|^URIs:.*|URIs: $NIWA_UBUNTU_MIRROR|" /etc/apt/sources.list.d/ubuntu.sources
cat > /etc/apt/apt.conf.d/99niwa <<'E'
APT::Install-Recommends "false";
DPkg::Lock::Timeout "120";
Acquire::Retries "8";
Acquire::http::Timeout "10";
Acquire::https::Timeout "10";
E
apt-get update -qq
