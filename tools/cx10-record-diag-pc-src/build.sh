#!/bin/sh
# Rebuild cx10-record-diag.exe / cx10-record-diag-en.exe (Windows x64).
# Read-only SSH diagnostic for CX10 recording failure: SD mount/partitions,
# kestrel --recordings, DVR settings, log; 1MB write test deleted after.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
gofmt -l .
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-record-diag.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-record-diag-en.exe .
echo "built: ../cx10-record-diag.exe (zh) + ../cx10-record-diag-en.exe (English version)"
sha256sum ../cx10-record-diag.exe ../cx10-record-diag-en.exe
