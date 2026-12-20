#!/bin/sh
# 重建 cx10-flasher.exe（Windows x64，單檔、免安裝、雙擊一鍵啟動）。
# 需要 Go 工具鏈。會先把 ../../flasher-cx10 的執行必需檔案同步到
# web/、把 build-output 的 board-401 .fwu 同步到 firmware/ 再內嵌編譯。
# 排除 test/、tools/、docs/、.github 等非執行必需內容。
set -e
cd "$(dirname "$0")"
SRC=../../flasher-cx10
FWU=../../build-output/fpvos-ascent-f401-bt1120-2026.11.beta1+g61f4aaa9-dirty.fwu

rm -rf web firmware
mkdir -p web firmware
# 根目錄網頁檔案
cp "$SRC"/index.html "$SRC"/steadydigital-prepare.html web/
cp "$SRC"/*.js web/
# 子目錄：devices / stages / transports / fonts / assets
cp -R "$SRC"/devices "$SRC"/stages "$SRC"/fonts "$SRC"/assets web/
mkdir -p web/transports
cp "$SRC"/transports/ascent.js "$SRC"/transports/web-serial.js \
   "$SRC"/transports/p1-hid.js web/transports/
cp "$FWU" firmware/

go vet ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-flasher.exe .
echo "built: ../cx10-flasher.exe"
