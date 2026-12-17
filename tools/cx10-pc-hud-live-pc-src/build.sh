#!/bin/sh
# Rebuild cx10-pc-hud-live-v14.exe / cx10-pc-hud-live-v14-en.exe (Windows x64).
# VLC-style HUD live viewer: installed VLC (mpv/ffplay fallback)
# does HW decode + GPU render + audio; this exe relays the TS
# locally and draws the HUD overlay. No embedded ffmpeg (v13's
# BGRA pipe + GDI scaling saturated weak PCs and reconnect-
# looped; the gyan ffmpeg has no SDL2 output device).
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
    go build -trimpath -ldflags="-s -w" -o ../cx10-pc-hud-live-v14.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-pc-hud-live-v14-en.exe .
echo "built: ../cx10-pc-hud-live-v14.exe (zh) + ../cx10-pc-hud-live-v14-en.exe (English version)"
sha256sum ../cx10-pc-hud-live-v14.exe ../cx10-pc-hud-live-v14-en.exe
