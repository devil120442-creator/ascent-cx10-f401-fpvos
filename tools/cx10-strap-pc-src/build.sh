#!/bin/sh
# 重建 cx10-strap.exe（Windows x64，單檔、雙擊執行）。
set -e
cd "$(dirname "$0")"
go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-strap.exe .
echo "built: ../cx10-strap.exe"
sha256sum ../cx10-strap.exe
