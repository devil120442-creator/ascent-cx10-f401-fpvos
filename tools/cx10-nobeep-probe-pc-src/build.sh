#!/bin/sh
# Rebuild cx10-nobeep-probe.exe / -en.exe (Windows x64).
# One-click read-only probe for occasional no-beep no-boot: watches
# UART + SSH across power cycles and classifies how far each got.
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
    go build -trimpath -ldflags="-s -w" -o ../cx10-nobeep-probe.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-nobeep-probe-en.exe .
echo "built: ../cx10-nobeep-probe.exe (zh) + ../cx10-nobeep-probe-en.exe (English version)"
sha256sum ../cx10-nobeep-probe.exe ../cx10-nobeep-probe-en.exe
