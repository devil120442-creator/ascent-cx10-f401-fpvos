#!/bin/sh
# Rebuild cx10-usb-stream-v4.exe / -v4-en.exe (Windows x64).
# One-click: check r83 USB live server (MPEG-TS + AAC audio) on 192.168.3.1:8080, launch ffplay/VLC
# with the correct stream URL. Writes nothing to the goggles.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-usb-stream-v4.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-usb-stream-v4-en.exe .
echo "built: ../cx10-usb-stream-v4.exe (zh) + ../cx10-usb-stream-v4-en.exe (English version)"
sha256sum ../cx10-usb-stream-v4.exe ../cx10-usb-stream-v4-en.exe
