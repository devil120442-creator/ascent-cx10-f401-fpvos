#!/bin/sh
# 重建 cx10-vin-calib.exe / cx10-vin-calib-en.exe（Windows x64）。
# CX10 HUD RX SUPPLY 分壓比校準：需先刷 lou-base r18 校準版
# （vin-channel=1、ratio=1000，in0_input 顯示 ADC pin mV）。
# SSH 讀 in0_input 多次平均 + 使用者輸入電表供電電壓 V，
# 算 vin-ratio-permille 並存 log；唯讀，不寫裝置。
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-vin-calib.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-vin-calib-en.exe .
echo "built: ../cx10-vin-calib.exe (zh) + ../cx10-vin-calib-en.exe (English version)"
sha256sum ../cx10-vin-calib.exe ../cx10-vin-calib-en.exe
