#!/bin/sh
set -eu
W=/tmp/lou-ab-fix
B=$HOME/workspace/.fpvos-build/output/ascent-f401/build/fpvos-update-1
L=$HOME/workspace/fpvOS-ascent-goggles/upstream-integration/lou-ab-backend
P=$HOME/workspace/fpvOS-ascent-goggles/upstream-integration/patches/backends/ascent-f401
HOSTBIN=$HOME/workspace/.fpvos-build/output/ascent-f401/host/bin
ACC=$HOSTBIN/aarch64-buildroot-linux-musl-gcc
ASTRIP=$HOSTBIN/aarch64-buildroot-linux-musl-strip
cd "$W"
# profiles
python3 "$B/generate-profile.py" "$L/profile.json" profile-lou.c
python3 "$B/generate-profile.py" "$P/profile.json" profile-orig.c
grep names profile-lou.c profile-orig.c

build() { # $1=cc $2=out $3=profile.c $4=images.c $5=nand.c $6=extra-defs $7=link-flags
  cc=$1; out=$2; prof=$3; img=$4; nand=$5; defs=$6; lf=$7
  # shellcheck disable=SC2086
  $cc -O2 -Wall -Wextra -Werror -I"$B/src" -I"$B/backends/ascent-f401" $defs \
    -Dmain=fpvos_receiver_main -c "$B/src/receiver.c" -o "$out.receiver.o"
  # shellcheck disable=SC2086
  $cc -O2 -Wall -Wextra -Werror -I"$B/src" -I"$B/backends/ascent-f401" $defs \
    -Dmain=fpvos_verify_main -c "$B/src/verify.c" -o "$out.verify.o"
  # shellcheck disable=SC2086
  $cc -O2 -Wall -Wextra -Werror -I"$B/src" -I"$B/backends/ascent-f401" $defs \
    -Dmain=fpvos_nand_main -c "$nand" -o "$out.nand.o"
  # shellcheck disable=SC2086
  $cc -O2 -Wall -Wextra -Werror -I"$B/src" -I"$B/backends/ascent-f401" $defs \
    "$B/src/main.c" "$out.receiver.o" "$out.verify.o" "$prof" \
    "$B/src/bootstrap-common.c" "$B/backends/ascent-f401/bootstrap.c" \
    "$B/bootstrap-resources.c" "$img" "$out.nand.o" $lf -o "$out"
}

# 1) aarch64 shipped lou-ab backend (fixed nand.c: VERIFY_PROGRAM=/proc/self/exe)
build "$ACC" fpvos-update-lou-ab profile-lou.c "$L/images.c" "$L/nand.c" "" "-static"
"$ASTRIP" --remove-section=.comment --remove-section=.note fpvos-update-lou-ab
# 2) x86 fixed, mock WORK/ROOT_IMAGES
build gcc x86-fixed profile-lou.c "$L/images.c" "$L/nand.c" \
  "-DWORK=\"/tmp/lou-ab-fix/work\" -DROOT_IMAGES=\"/tmp/lou-ab-fix/root-images\"" ""
# 3) x86 OLD behaviour: install-time verify execs the "installed" old-profile binary
build gcc x86-old profile-lou.c "$L/images.c" "$L/nand.c" \
  "-DWORK=\"/tmp/lou-ab-fix/work\" -DROOT_IMAGES=\"/tmp/lou-ab-fix/root-images\" -DVERIFY_PROGRAM=\"/tmp/lou-ab-fix/x86-installed-verify\"" ""
# 4) x86 "installed r24" backend: original profile + original images/nand
build gcc x86-installed-verify profile-orig.c "$P/images.c" "$P/nand.c" \
  "-DWORK=\"/tmp/lou-ab-fix/work\" -DROOT_IMAGES=\"/tmp/lou-ab-fix/root-images\"" ""
ls -la fpvos-update-lou-ab x86-fixed x86-old x86-installed-verify
sha256sum fpvos-update-lou-ab
file fpvos-update-lou-ab
