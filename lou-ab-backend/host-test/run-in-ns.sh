#!/bin/sh
set -eu
mount -t tmpfs tmpfs /sys/class
ln -s /tmp/lou-ab-fix/sys-mtd /sys/class/mtd
mkdir -p /tmp/lou-ab-fix/hostdev
for n in null zero full random urandom; do touch /tmp/lou-ab-fix/hostdev/$n; mount --bind /dev/$n /tmp/lou-ab-fix/hostdev/$n; done
mount -t tmpfs tmpfs /dev
for n in null zero full random urandom; do touch /dev/$n; mount --bind /tmp/lou-ab-fix/hostdev/$n /dev/$n; done
for i in 0 1 2 3; do ln -s /tmp/lou-ab-fix/nand/mtd$i.bin /dev/mtd$i; done
export LD_PRELOAD=/tmp/lou-ab-fix/mock.so
export MOCK_MODEL=/tmp/lou-ab-fix/model
exec "$@"
