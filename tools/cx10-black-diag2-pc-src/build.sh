#!/bin/sh
# Rebuild cx10-black-diag2.exe / cx10-black-diag2-en.exe (Windows x64).
# Read-only SSH diagnostic for the r18-calib black screen:
# i2c nodes, LCD bias, panel ADC, hwmon, DT vin, kestrel, dmesg.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-black-diag2.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-black-diag2-en.exe .
echo "built: ../cx10-black-diag2.exe (zh) + ../cx10-black-diag2-en.exe (English version)"
sha256sum ../cx10-black-diag2.exe ../cx10-black-diag2-en.exe
