#!/bin/sh
# Build the CX10 USB gallery daemon (r109 candidate): one static
# binary, MTP mode + --msc mass-storage mode (iPhone Files).
set -e
cd "$(dirname "$0")"
gcc -DHOST_TEST -pthread -Wall -Wextra -O2 -o /tmp/cx10-gallery-mtp-test cx10-gallery-mtp.c
timeout 10 /tmp/cx10-gallery-mtp-test
../cx10-usb-gallery-msc-src/build.sh
export PATH="$HOME/workspace/.tools/cross-bin:$PATH"
aarch64-linux-gnu-gcc -static -pthread -Os -ffunction-sections -fdata-sections \
    -Wl,--gc-sections -Wall -Wextra -Dmain=cx10_msc_main \
    -c ../cx10-usb-gallery-msc-src/cx10-gallery-msc.c -o /tmp/cx10-gallery-msc.o
aarch64-linux-gnu-gcc -static -pthread -Os -ffunction-sections -fdata-sections \
    -Wl,--gc-sections -Wall -Wextra -o cx10-gallery-mtp \
    cx10-gallery-mtp.c /tmp/cx10-gallery-msc.o
aarch64-linux-gnu-strip cx10-gallery-mtp
file cx10-gallery-mtp
sha256sum cx10-gallery-mtp
