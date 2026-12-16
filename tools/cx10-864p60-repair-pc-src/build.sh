#!/bin/sh
# Rebuild cx10-864p60-repair.exe / -en.exe (Windows x64).
# One-click repair for a 864p60 probe interrupted by power loss:
# receiver.conf left at 1536x864@60 (not in kFpvModes, menu Video Mode
# blank) is set back to 864p120. Backup beside the conf on /persist,
# md5-gated; unconfirmed kestrel stop means no overwrite.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-864p60-repair.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-864p60-repair-en.exe .
echo "built: ../cx10-864p60-repair.exe (zh) + ../cx10-864p60-repair-en.exe (English version)"
sha256sum ../cx10-864p60-repair.exe ../cx10-864p60-repair-en.exe
