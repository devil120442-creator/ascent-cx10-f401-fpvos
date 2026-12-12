# Documents — English summaries

Most documents are in Traditional Chinese; this page summarizes each in
English. See [../README.en.md](../README.en.md) for the full history.

- `display-bringup.md` — Display bring-up log: first light (r14), the
  yellow/purple posterized-color investigation r14–r31 with every excluded
  hypothesis, lou A/B and component bisect, and the lou-base r1–r9 line
  (keys, radio firmware switching, settings sync).
- `flash-package.md` — Flashing package design: one-click PC tools,
  preflight/verify/hash checks, no-write failure modes, UART boot-log
  capture merged into a single install log.
- `CX10-F401-PORT-PLAN.md` — Original port plan for board 401: hardware
  inventory, display/keys/radio/battery findings, open blockers.
- `CX10-F401-REPORT-2026-12-11.md` — Stock firmware analysis report
  (2026-12-11): extraction, NAND layout, display chain, key ADC table,
  radio GPIOs, bb_demo register recovery.
- `stock-update-route.md` — Stock update mechanism: RSA-2048 signature
  enforced before writing, partition delete/recreate behavior, why the
  stock mechanism cannot install fpvOS, recovery value.
- `goggles-l-fork-comparison.md` — Comparison with carabidulebabat (lou)'s
  fork branch vs. his actual .fwu binary (they differ) and vs. this port.
- `radio-sdio-vqmmc.md` — Radio SDIO fix: GPIO35 is the radio vqmmc supply;
  missing node kept mmc0 down until r19.
- `bb-demo-derivation.md` — Recovering all 704 bb_demo register defaults
  with a bounded RISC-V + T-Head simulator; deriving radio.json.
- `d1-d2-measurement-plan.md` — Hardware measurement plan for the two
  remaining display unknowns: GM8827C I2C bus/address (D1) and PDWN pin
  GPIO20 vs GPIO68 (D2).
- `hardware-verify.md` — Hardware verification checklist and results
  (DRAM, NAND offsets, key ADC readings, GPIO claims).
- `open8030-flags-f401.md` — Open8030 build flags for board 401.
- `INTEGRATION.md` / `WRITE-PLAN.md` — Upstream integration plan: patches,
  defconfig, flasher profile, GPT/bank handling for a future PR.
- `analog-ascention-cx10-feasibility.md` — AnalogAscention (software analog
  reception) feasibility on CX10: CPU and SDIO bandwidth make it unlikely;
  low-cost validation steps listed.
- `updates/` — Per-build notes r13–r31 and lou-base r1–r9 (Chinese), each
  with the single variable changed, result, and what it excluded.
