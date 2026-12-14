#!/bin/sh
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../cx10-air-audio-capture.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-air-audio-capture-en.exe .
sha256sum ../cx10-air-audio-capture.exe ../cx10-air-audio-capture-en.exe
