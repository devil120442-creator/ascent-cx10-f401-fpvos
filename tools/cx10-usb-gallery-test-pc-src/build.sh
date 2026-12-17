#!/bin/sh
# Rebuild cx10-usb-gallery-test-v13.exe / -en.exe (Windows x64).
# One-click auto test for the USB gallery MTP switch: Windows
# PnP snapshot + goggles SSH log + 90 s enumeration watch.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
export GOPATH="${GOPATH:-$HOME/workspace/.tools/gopath}"
export GOCACHE="${GOCACHE:-$HOME/workspace/.tools/gocache}"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-usb-gallery-test-v13.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-usb-gallery-test-v13-en.exe .
echo "built: ../cx10-usb-gallery-test-v13.exe (zh) + ../cx10-usb-gallery-test-v13-en.exe (English version)"
sha256sum ../cx10-usb-gallery-test-v13.exe ../cx10-usb-gallery-test-v13-en.exe
