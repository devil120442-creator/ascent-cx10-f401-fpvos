#!/bin/sh
# Rebuild cx10-120fps-diag-v2.exe / -en.exe (Windows x64).
# One-click read-only 120fps stutter diagnostic: pacing/frame/link stats.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-120fps-diag-v2.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-120fps-diag-v2-en.exe .
echo "built: ../cx10-120fps-diag-v2.exe (zh) + ../cx10-120fps-diag-v2-en.exe (English version)"
sha256sum ../cx10-120fps-diag-v2.exe ../cx10-120fps-diag-v2-en.exe
