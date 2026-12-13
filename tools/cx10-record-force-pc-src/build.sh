#!/bin/sh
# Rebuild cx10-record-force-v2.exe / cx10-record-force-v2-en.exe (Windows x64).
# v2: waits for video_fps>0 before triggering ([NO-VIDEO] verdict, no
# dead-key misjudge), unique write-test file + stale cleanup, exact
# WRITE-SKIP reasons. SSH diagnostic + force-trigger: collects SD/
# panel/log evidence, sends record over the control socket, observes,
# stops what it started, else watches 20 s for a physical REC press.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
gofmt -l .
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-record-force-v2.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-record-force-v2-en.exe .
echo "built: ../cx10-record-force-v2.exe (zh) + ../cx10-record-force-v2-en.exe (English version)"
sha256sum ../cx10-record-force-v2.exe ../cx10-record-force-v2-en.exe
