#!/bin/sh
# DRAFT — host-side only, NOT verified on hardware, DO NOT APPLY DIRECTLY.
# 草稿、主機端、待實機 GPT 驗證、不可直接套用。
# Upstream reference: fpvOS commit 61f4aaa (~/workspace/fpvOS-upstream, read-only).
# No U-Boot password bypass, no brute force, no USB RAM/download-mode entry.
# Do not claim this is flashable or verified until live GPT reads and the
# three hardware conflicts are settled (see backends/ascent-f401/README.md).
# Forked from backends/ascent-vrx/bootstrap.sh; UNCHANGED shared logic. CX10 stock DTB bootargs confirm flagfile=/usrdata/sirius-clean-system-flag.
# Sourced by stock's consumed one-shot web: clean hook. No firmware writes here.
set -eu
[ "${upgrade_mode:-}" = web ]
[ "${flagfile:-}" = /factory/sirius-clean-system-flag ]
[ ! -e "$flagfile" ]
case "$(tr '\000' ' ' </proc/$$/cmdline)" in
    */etc/init.d/start_clean_system.sh*) ;;
    *) exit 1 ;;
esac
chmod 700 /usrdata/fpvos-update
export FPVOS_BOOTSTRAP_HOOK=stock-clean
exec /usrdata/fpvos-update bootstrap
exit 1
