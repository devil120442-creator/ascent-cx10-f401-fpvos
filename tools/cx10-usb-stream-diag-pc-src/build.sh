#!/bin/sh
# Rebuild cx10-usb-stream-diag.exe / -en.exe (Windows x64).
# One-click read-only diagnosis for r80 USB stream "page does nothing":
# PC network/HTTP probes + SSH socket/setting/log check. Writes nothing.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-usb-stream-diag.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-usb-stream-diag-en.exe .
echo "built: ../cx10-usb-stream-diag.exe (zh) + ../cx10-usb-stream-diag-en.exe (English version)"
sha256sum ../cx10-usb-stream-diag.exe ../cx10-usb-stream-diag-en.exe
