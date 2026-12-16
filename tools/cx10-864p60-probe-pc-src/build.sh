#!/bin/sh
# Rebuild cx10-864p60-probe-v2.exe / -v2-en.exe (Windows x64).
# One-click 864p60 probe v2: backup receiver.conf (md5-gated),
# ch0_fps 120->60, restart kestrel, monitor fresh log lines only,
# always restore + verify md5/conf-readback/fresh 864p120 report.
# v1 (cx10-864p60-probe.exe) must not be run formally; -dry-run only.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-864p60-probe-v2.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-864p60-probe-v2-en.exe .
echo "built: ../cx10-864p60-probe-v2.exe (zh) + ../cx10-864p60-probe-v2-en.exe (English version)"
sha256sum ../cx10-864p60-probe-v2.exe ../cx10-864p60-probe-v2-en.exe
