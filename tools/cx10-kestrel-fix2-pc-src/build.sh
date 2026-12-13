#!/bin/sh
# Rebuild cx10-kestrel-fix2.exe / cx10-kestrel-fix2-en.exe (Windows x64).
# Kestrel segfault repair v2: mount SD (S45/manual exfat), restore v1
# backup settings (receiver/ui/peer) or seed code defaults, fix the
# /var/lib/kestrel symlink, restart kestrel, verify no signal=11.
export PATH="$HOME/workspace/.tools/go/bin:$PATH"
set -e
cd "$(dirname "$0")"
go vet ./...
go vet -tags en ./...
go test ./...
go test -tags en ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o ../cx10-kestrel-fix2.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -tags en -trimpath -ldflags="-s -w" -o ../cx10-kestrel-fix2-en.exe .
echo "built: ../cx10-kestrel-fix2.exe (zh) + ../cx10-kestrel-fix2-en.exe (English version)"
sha256sum ../cx10-kestrel-fix2.exe ../cx10-kestrel-fix2-en.exe
