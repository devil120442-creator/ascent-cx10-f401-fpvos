#!/bin/sh
# 重建 cx10-probe.exe（Windows x64，單檔、免安裝、雙擊執行）。
# 需要 Go 工具鏈；會先把 ../cx10-probe.sh 同步為內嵌的 probe.sh。
set -e
cd "$(dirname "$0")"
cp ../cx10-probe.sh probe.sh
go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-probe.exe .
echo "built: ../cx10-probe.exe"
