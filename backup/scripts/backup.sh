#!/bin/bash

SOURCE="/home/$USER/"
DEST="/mnt/backups1tb_hdd/sys_fedora"

rsync -avh --delete \
  --exclude=".cache" \
  --exclude="Downloads" \
  --exclude="Descargas" \
  --exclude="*.iso" \
  --exclude=".wine" \
  --exclude=".cargo" \
  --exclude=".mozilla" \
  --exclude="Docs/dev/xen/kernels" \
  "$SOURCE" "$DEST"
