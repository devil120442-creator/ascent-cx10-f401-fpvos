#!/bin/sh
# Rebuild cx10-kestrel-fix3.exe / cx10-kestrel-fix3-en.exe (Windows x64).
# Kestrel segfault repair v3: restore original receiver.conf from
# backup, force stock radio (ar8030_firmware 0 + persist flag stock),
# reboot, reconnect, verify kestrel stable with no signal=11.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-kestrel-fix3.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-kestrel-fix3-en.exe .
echo "built: ../cx10-kestrel-fix3.exe (zh) + ../cx10-kestrel-fix3-en.exe (English version)"
sha256sum ../cx10-kestrel-fix3.exe ../cx10-kestrel-fix3-en.exe
