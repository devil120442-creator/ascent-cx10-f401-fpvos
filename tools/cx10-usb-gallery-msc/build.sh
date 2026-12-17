#!/bin/sh
# Build CX10 USB gallery mass-storage daemon (r108 candidate).
set -e
cd "$(dirname "$0")"
gcc -DHOST_TEST -pthread -Wall -Wextra -O2 -o /tmp/cx10-gallery-msc-test cx10-gallery-msc.c
timeout 30 /tmp/cx10-gallery-msc-test
export PATH="$HOME/workspace/.tools/cross-bin:$PATH"
aarch64-linux-gnu-gcc -static -pthread -Os -ffunction-sections -fdata-sections \
    -Wl,--gc-sections -Wall -Wextra -o cx10-gallery-msc cx10-gallery-msc.c
aarch64-linux-gnu-strip cx10-gallery-msc
file cx10-gallery-msc
sha256sum cx10-gallery-msc
