#!/bin/sh
# 重建 cx10-radio-switch.exe（Windows x64）。
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-radio-switch.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-radio-switch-en.exe .
echo "built: ../cx10-radio-switch.exe (zh) + ../cx10-radio-switch-en.exe (English version)"
sha256sum ../cx10-radio-switch.exe ../cx10-radio-switch-en.exe
