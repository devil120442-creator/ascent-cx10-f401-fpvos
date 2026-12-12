# DRAFT — host-side only, NOT verified on hardware, DO NOT APPLY DIRECTLY.
# 草稿、主機端、待實機 GPT 驗證、不可直接套用。
# Upstream reference: fpvOS commit 61f4aaa (~/workspace/fpvOS-upstream, read-only).
# No U-Boot password bypass, no brute force, no USB RAM/download-mode entry.
# Do not claim this is flashable or verified until live GPT reads and the
# three hardware conflicts are settled (see backends/ascent-f401/README.md).
# Forked from backends/ascent-vrx/backend.mk; paths only.
# Caddx Ascent Goggles CX10 (Gnd401) NAND layout and stock-runtime policy.
define FPVOS_UPDATE_BUILD_BACKEND_CMDS
	$(TARGET_CC) $(TARGET_CFLAGS) -Wall -Wextra -Werror -I$(@D)/src \
		-Dmain=fpvos_nand_main -c $(@D)/backends/ascent-f401/nand.c -o $(@D)/nand.o
endef

define FPVOS_UPDATE_INSTALL_BACKEND_CMDS
	ln -sf fpvos-update $(TARGET_DIR)/usr/sbin/ar9311-nandctl
	$(INSTALL) -D -m 0755 $(@D)/backends/ascent-f401/update-helper $(TARGET_DIR)/usr/libexec/fpvos-update-backend
endef
