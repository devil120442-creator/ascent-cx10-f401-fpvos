#!/bin/sh
# Rebuild cx10-pc-hud-live-v11.exe / cx10-pc-hud-live-v11-en.exe (Windows x64).
# Standalone HUD live viewer: embedded ffmpeg, no VLC needed.
# Needs assets/ffmpeg.exe.zip (gyan.dev essentials, same file as
# cx10-hud-compose-pc-src/assets/; the binary is not kept in git).
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
gofmt -l .
go vet ./...
go vet -tags en ./...
GOOS=windows go vet ./...
GOOS=windows go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-pc-hud-live-v11.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-pc-hud-live-v11-en.exe .
echo "built: ../cx10-pc-hud-live-v11.exe (zh) + ../cx10-pc-hud-live-v11-en.exe (English version)"
sha256sum ../cx10-pc-hud-live-v11.exe ../cx10-pc-hud-live-v11-en.exe
