[ -z "${NIWA_OPENSUSE_MIRROR:-}" ] || sed -i -E "s|https?://download.opensuse.org|$NIWA_OPENSUSE_MIRROR|" /etc/zypp/repos.d/*.repo
