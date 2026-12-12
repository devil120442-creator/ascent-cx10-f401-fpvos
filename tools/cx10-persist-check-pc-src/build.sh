#!/bin/sh
# 重建 cx10-persist-check.exe（Windows x64，單檔、雙擊執行）。
set -e
cd "$(dirname "$0")"
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-persist-check.exe .
echo "built: ../cx10-persist-check.exe"
sha256sum ../cx10-persist-check.exe
ls -l ../cx10-persist-check.exe
