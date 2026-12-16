#!/bin/sh
# Rebuild cx10-864p60-probe.exe / -en.exe (Windows x64).
# One-click 864p60 probe: backup receiver.conf, ch0_fps 120->60,
# restart kestrel, monitor, always restore + verify 864p120.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-864p60-probe.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-864p60-probe-en.exe .
echo "built: ../cx10-864p60-probe.exe (zh) + ../cx10-864p60-probe-en.exe (English version)"
sha256sum ../cx10-864p60-probe.exe ../cx10-864p60-probe-en.exe
