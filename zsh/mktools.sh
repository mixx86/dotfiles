#!/usr/bin/env bash
# mktools <project> -- copy ~/Docs/dev/xen/<project> to
# ~/Docs/dev/xen/artifacts/<project>/rootfs/root/xen and build and install the
# Xen tools there with /root/install-xen-tools.sh, inside an arm64 chroot.
set -euo pipefail

xen="$HOME/Docs/dev/xen"

if [ $# -ne 1 ] || [ -z "$1" ]; then
    echo "usage: mktools <project>" >&2
    exit 1
fi

case "$1" in
    */* | . | .. | base)
        echo "mktools: invalid project name: $1" >&2
        exit 1
        ;;
esac

src="$xen/$1"
rootfs="$xen/artifacts/$1/rootfs"

if [ ! -f "$src/xen/Makefile" ] || [ ! -d "$src/tools" ]; then
    echo "mktools: $src is not a Xen source tree" >&2
    exit 1
fi

if [ ! -d "$rootfs" ]; then
    echo "mktools: no rootfs at $rootfs, run 'mkart $1' first" >&2
    exit 1
fi

if ! sudo test -x "$rootfs/root/install-xen-tools.sh"; then
    echo "mktools: $rootfs/root/install-xen-tools.sh is missing" >&2
    exit 1
fi

# The working tree is copied as it is, uncommitted changes included.
# .git is not needed to build the tools.
sudo rsync -a --delete --exclude=.git "$src/" "$rootfs/root/xen/"

mounted=()
cleanup() {
    local i
    for (( i = ${#mounted[@]} - 1; i >= 0; i-- )); do
        sudo umount "${mounted[i]}" || echo "mktools: could not unmount ${mounted[i]}" >&2
    done
}
trap cleanup EXIT

sudo mount -t proc proc "$rootfs/proc";    mounted+=("$rootfs/proc")
sudo mount -t sysfs sysfs "$rootfs/sys";   mounted+=("$rootfs/sys")
sudo mount --bind /dev "$rootfs/dev";      mounted+=("$rootfs/dev")
sudo mount --bind /dev/pts "$rootfs/dev/pts"; mounted+=("$rootfs/dev/pts")

sudo chroot "$rootfs" /root/install-xen-tools.sh /root/xen
