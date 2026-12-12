# Draft message to carabidulebabat — CX10 display comparison (2026-12-12)

Context: r19–r21 excluded PDWN handling, bridge@39 node, and S45 shape;
fork diff shows VO registers/CSC/DTS display nodes identical, yet his unit
works normally and the user's is garbled. Remaining discriminators are
outside the fork's 18 files: his actual built image vs branch, hardware
revision, cold-vs-warm boot state, kestrel runtime source. Asking in
parallel with r22 saves flash cycles. English draft (GitHub lingua franca;
adjust if their chat uses another language).

---

Hi, quick update and a comparison question. Your modified flasher proved
the install channel — I built a corrected CX10 profile/backend from it,
and fpvOS now boots on my CX10. Radio also works now (mmc0 was missing
the GPIO35 vqmmc regulator node; your fork had that right).

One problem remains: my display lights with correct geometry but garbled
(yellow-purple posterized) colors. I've diffed my build against your
branch: VO registers, CSC, DTS display nodes are identical; I also tried
your exact S45 shape and PDWN=GPIO20 handling, and forcing the GM8827C
init table to i2c4/0x39 (readback ~0, so 0x39 isn't the bridge). Still
garbled. Since your unit works normally, the difference must be outside
the branch files. Could you share:

1. The exact image you flashed — filename/SHA-256, and whether it was
   built purely from branch commit 4c20899 on which upstream base, or
   with any local/uncommitted changes not in the branch?
2. Your board revision silkscreen (mine is F401 V2.0), hardware string,
   and stock firmware version before flashing?
3. A photo of the Ready/menu screen, and whether colors are correct
   from a cold boot (battery disconnected) or only after a warm reboot?
4. A boot log / dmesg from your unit?
5. Which kestrel runtime is in your image — pinned official or
   self-built — and stock bb_demo or Open8030 for radio?

In return I can share: the live key path is the I2C-1 0x54 panel ADC
(the SoC ADC path in your branch is dead code), the radio GPIO35 fix
confirmed on hardware, and one caution — the return-to-stock path in
the gl2 package looks broken, so be careful testing that.

Thanks!
