#!/bin/sh
# Rebuild cx10-nolink-watch-v3.exe / -en.exe (Windows x64).
# One-click read-only watch for no-link / repeated reboot:
# polls uptime/boot_id/kestrel pid/link log over USB SSH.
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
    go build -trimpath -ldflags="-s -w" -o ../cx10-nolink-watch-v3.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-nolink-watch-v3-en.exe .
echo "built: ../cx10-nolink-watch-v3.exe (zh) + ../cx10-nolink-watch-v3-en.exe (English version)"
sha256sum ../cx10-nolink-watch-v3.exe ../cx10-nolink-watch-v3-en.exe
