#!/bin/sh
# 重建 cx10-radio-switch.exe（Windows x64）。
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-radio-switch.exe .
echo "built: ../cx10-radio-switch.exe"
sha256sum ../cx10-radio-switch.exe
