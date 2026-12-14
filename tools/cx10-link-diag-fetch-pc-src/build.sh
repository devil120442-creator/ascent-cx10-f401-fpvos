#!/bin/sh
# Rebuild cx10-link-diag-fetch.exe / -en.exe (Windows x64).
# One-click read-only fetch of the r44 link diag log over SSH.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-link-diag-fetch.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-link-diag-fetch-en.exe .
echo "built: ../cx10-link-diag-fetch.exe (zh) + ../cx10-link-diag-fetch-en.exe (English version)"
sha256sum ../cx10-link-diag-fetch.exe ../cx10-link-diag-fetch-en.exe
