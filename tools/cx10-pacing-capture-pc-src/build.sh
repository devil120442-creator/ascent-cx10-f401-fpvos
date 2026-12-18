#!/bin/sh
# Rebuild cx10-pacing-capture.exe / -en.exe (Windows x64) + zip.
# One-click 120->60 pacing baseline capture (Dot option 3): guides
# 720p60 / 864p60 / 864p120 / 864p120-repeat ltrace segments over
# SSH, downloads each trace with completeness validation and runs
# the embedded analyzer. Read-only except DIR/ltrace.req; stops
# with an evidence log when the running build has no --trace-dir.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
export GOPATH="${GOPATH:-$HOME/workspace/.tools/gopath}"
export GOCACHE="${GOCACHE:-$HOME/workspace/.tools/gocache}"
set -e
cd "$(dirname "$0")"
gofmt -l .
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-pacing-capture.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-pacing-capture-en.exe .
rm -f ../cx10-pacing-capture.zip
zip -j ../cx10-pacing-capture.zip \
    ../cx10-pacing-capture.exe \
    ../cx10-pacing-capture-en.exe \
    cx10-pacing-capture-readme.txt
echo "built: ../cx10-pacing-capture.exe (zh) + ../cx10-pacing-capture-en.exe (English version) + ../cx10-pacing-capture.zip"
sha256sum ../cx10-pacing-capture.exe ../cx10-pacing-capture-en.exe ../cx10-pacing-capture.zip
