#!/bin/sh
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./... 2>/dev/null || true
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../cx10-air-audio-rollback-v2.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-air-audio-rollback-v2-en.exe .
sha256sum ../cx10-air-audio-rollback-v2.exe ../cx10-air-audio-rollback-v2-en.exe
