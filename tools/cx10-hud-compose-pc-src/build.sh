#!/bin/sh
# Rebuild cx10-hud-compose-v4.exe / cx10-hud-compose-en-v4.exe (Windows x64, GUI).
# Native Win32 UI: drag & drop / pick files & folders, batch list, progress,
# cancel, log. Console batch mode remains with -cli.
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
    go build -trimpath -ldflags="-s -w -H windowsgui" -o ../cx10-hud-compose-v4.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w -H windowsgui" -o ../cx10-hud-compose-en-v4.exe .
echo "built: ../cx10-hud-compose-v4.exe (zh GUI) + ../cx10-hud-compose-en-v4.exe (English version GUI)"
sha256sum ../cx10-hud-compose-v4.exe ../cx10-hud-compose-en-v4.exe
