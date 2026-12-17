#!/bin/sh
# Rebuild cx10-pc-screen.exe / cx10-pc-screen-en.exe (Windows x64).
# One-click: capture the PC desktop (embedded ffmpeg, gdigrab),
# encode H.265 (hevc_qsv, else libx265 ultrafast) and push Annex-B
# to the goggles' PC screen receiver (r89, 192.168.3.1:8081).
# assets/ffmpeg.exe.zip is the same embedded ffmpeg as the HUD
# compose tool and is not committed to GitHub.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-pc-screen.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-pc-screen-en.exe .
echo "built: ../cx10-pc-screen.exe (zh) + ../cx10-pc-screen-en.exe (English version)"
sha256sum ../cx10-pc-screen.exe ../cx10-pc-screen-en.exe
