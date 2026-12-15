#!/bin/sh
# Rebuild cx10-40mhz-bench.exe / -en.exe (Windows x64).
# One-click 40MHz bench: SSH write /tmp/bw.req gear 5, monitor log, verdict.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-40mhz-bench.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-40mhz-bench-en.exe .
echo "built: ../cx10-40mhz-bench.exe (zh) + ../cx10-40mhz-bench-en.exe (English version)"
sha256sum ../cx10-40mhz-bench.exe ../cx10-40mhz-bench-en.exe
