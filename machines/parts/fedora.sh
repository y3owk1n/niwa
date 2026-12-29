# cache: /var/cache/libdnf5
sed -i 's/^SELINUX=.*/SELINUX=permissive/' /etc/selinux/config
setenforce 0 || true
printf 'timeout=10\nminrate=200k\nmax_parallel_downloads=10\nkeepcache=1\n' >> /etc/dnf/dnf.conf # leave a server that stalls
