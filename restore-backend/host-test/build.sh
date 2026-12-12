#!/bin/sh
# Build restore backend (lou-ab source, profile counts [3,2] so
# vendor-restore kind=1 packages are accepted) + x86 mock variant.
set -eu
W=/tmp/cx10-restore-fix
B=$HOME/workspace/.fpvos-build/output/ascent-f401/build/fpvos-update-1
L=$HOME/workspace/fpvOS-ascent-goggles/upstream-integration/restore-backend
HOSTBIN=$HOME/workspace/.fpvos-build/output/ascent-f401/host/bin
ACC=$HOSTBIN/aarch64-buildroot-linux-musl-gcc
ASTRIP=$HOSTBIN/aarch64-buildroot-linux-musl-strip
mkdir -p "$W/work" "$W/root-images"
cd "$W"
python3 "$B/generate-profile.py" "$L/profile.json" profile-restore.c
grep -E "counts|restore" profile-restore.c || true

build() { # $1=cc $2=out $3=extra-defs $4=link-flags
  cc=$1; out=$2; defs=$3; lf=$4
  # shellcheck disable=SC2086
  $cc -O2 -Wall -Wextra -Werror -I"$B/src" -I"$B/backends/ascent-f401" $defs \
    -Dmain=fpvos_receiver_main -c "$B/src/receiver.c" -o "$out.receiver.o"
  # shellcheck disable=SC2086
  $cc -O2 -Wall -Wextra -Werror -I"$B/src" -I"$B/backends/ascent-f401" $defs \
    -Dmain=fpvos_verify_main -c "$B/src/verify.c" -o "$out.verify.o"
  # shellcheck disable=SC2086
  $cc -O2 -Wall -Wextra -Werror -I"$B/src" -I"$B/backends/ascent-f401" $defs \
    -Dmain=fpvos_nand_main -c "$L/nand.c" -o "$out.nand.o"
  # shellcheck disable=SC2086
  $cc -O2 -Wall -Wextra -Werror -I"$B/src" -I"$B/backends/ascent-f401" $defs \
    "$B/src/main.c" "$out.receiver.o" "$out.verify.o" profile-restore.c \
    "$B/src/bootstrap-common.c" "$B/backends/ascent-f401/bootstrap.c" \
    "$B/bootstrap-resources.c" "$L/images.c" "$out.nand.o" $lf -o "$out"
}

build "$ACC" fpvos-update-restore "" "-static"
"$ASTRIP" --remove-section=.comment --remove-section=.note fpvos-update-restore
cp fpvos-update-restore "$L/fpvos-update-restore"
build gcc x86-restore \
  "-DWORK=\"$W/work\" -DROOT_IMAGES=\"$W/root-images\"" ""
gcc -shared -fPIC -o mock.so "$L/host-test/mock.c" -ldl
ls -la fpvos-update-restore x86-restore mock.so
sha256sum fpvos-update-restore
file fpvos-update-restore
