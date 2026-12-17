#!/usr/bin/env bash
# mkart <project> -- create ~/Docs/dev/xen/artifacts/<project>/{patches,DTs,configs,binaries}
# and copy the base rootfs into <project>/rootfs (reflink, shares blocks until modified)
set -euo pipefail

base="$HOME/Docs/dev/xen/artifacts"
base_rootfs="$base/base/rootfs"

if [ $# -ne 1 ] || [ -z "$1" ]; then
    echo "usage: mkart <project>" >&2
    exit 1
fi

case "$1" in
    */* | . | .. | base)
        echo "mkart: invalid project name: $1" >&2
        exit 1
        ;;
esac

dir="$base/$1"
mkdir -p "$dir"/{patches,DTs,configs,binaries}

if [ -e "$dir/rootfs" ]; then
    echo "mkart: $dir/rootfs already exists, not copying" >&2
elif [ -d "$base_rootfs" ]; then
    # the rootfs has root-owned files, so sudo is needed to keep owners
    sudo cp -a --reflink=always "$base_rootfs" "$dir/rootfs"
else
    echo "mkart: no base rootfs at $base_rootfs, skipping" >&2
fi

echo "$dir"
