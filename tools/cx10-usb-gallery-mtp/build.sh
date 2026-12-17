#!/bin/sh
# Build the CX10 USB gallery MTP daemon (r100 candidate).
# Host protocol test first, then the aarch64 static binary that
# goes into the rootfs as /usr/sbin/cx10-gallery-mtp.
set -e
cd "$(dirname "$0")"
gcc -DHOST_TEST -Wall -Wextra -O2 -o /tmp/cx10-gallery-mtp-test cx10-gallery-mtp.c
timeout 10 /tmp/cx10-gallery-mtp-test
export PATH="$HOME/workspace/.tools/cross-bin:$PATH"
aarch64-linux-gnu-gcc -static -Os -ffunction-sections -fdata-sections \
    -Wl,--gc-sections -Wall -Wextra -o cx10-gallery-mtp cx10-gallery-mtp.c
aarch64-linux-gnu-strip cx10-gallery-mtp
file cx10-gallery-mtp
sha256sum cx10-gallery-mtp
