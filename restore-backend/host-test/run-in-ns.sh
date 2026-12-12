#!/bin/sh
set -eu
mount -t tmpfs tmpfs /sys/class
ln -s /tmp/cx10-restore-fix/sys-mtd /sys/class/mtd
mkdir -p /tmp/cx10-restore-fix/hostdev
for n in null zero full random urandom; do touch /tmp/cx10-restore-fix/hostdev/$n; mount --bind /dev/$n /tmp/cx10-restore-fix/hostdev/$n; done
mount -t tmpfs tmpfs /dev
for n in null zero full random urandom; do touch /dev/$n; mount --bind /tmp/cx10-restore-fix/hostdev/$n /dev/$n; done
for i in 0 1 2 3; do ln -s /tmp/cx10-restore-fix/nand/mtd$i.bin /dev/mtd$i; done
export LD_PRELOAD=/tmp/cx10-restore-fix/mock.so
export MOCK_MODEL=/tmp/cx10-restore-fix/model
exec "$@"
