#!/bin/sh
# 重建 cx10-display-diag.exe（Windows x64，單檔、免安裝、雙擊執行）。
# 需要 Go 工具鏈與 golang.org/x/crypto（go mod 會下載）。
set -e
cd "$(dirname "$0")"
go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-display-diag.exe .
echo "built: ../cx10-display-diag.exe"
