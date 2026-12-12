// DRAFT — host-side only, NOT verified on hardware, DO NOT APPLY DIRECTLY.
// Caddx Ascent Goggles CX10 (AR9311, Gnd401) talking to the fpvOS update
// service (USB 1d6b:0104) on fpvOS's own kernel; mirrors devices/fpvos-ar9311.js
// (Ascent VRX, Gnd485) with the CX10 policy values from
// board-401/profile.json. fpvOS need not be installed first: from stock
// firmware, an fpvOS .fwu picked for the Ascent Goggles CX10 profile uploads
// the RAM updater (stages/ar9311-bootstrap.js) and continues here; a CX10
// running fpvOS serves the same service (inittab).
// It installs a full fpvOS bundle or restores the original kernel/DTB.
//
// UNVERIFIED (do not fill in without evidence):
// - The updater's live identity strings: profile.json keeps legacy_service
//   "fpvOS AR9311 updater" and usb_identity ["1d6b","0104","fpvos-ascent-f401"],
//   but what the live CX10 updater actually reports for name/hardware/serial
//   is unverified. matchesFpvosAscentF401 below assumes Gnd401 /
//   fpvos-ascent-f401; confirm on hardware before trusting it.
// - The two bridge-mode USB IDs (4152:8030, 1d6b:8030) are shared
//   AR9311/fpvOS_usb values kept as a proposal; unverified on CX10.
// - No stock-side entry (ascent-vrx.js equivalent) is drafted here. Two
//   stock-side facts are now verified (see flasher-ascent-f401-note.md):
//   ASW board number is 1 and the stock RSA public key is byte-identical
//   to the VRX key (DER SHA-256 8a655791...), so signature verification can
//   be shared. Still unconfirmed: the CX10 stock USB identity strings and
//   the unlock flow. Do not draft the stock-side entry until those are
//   read from hardware.
// - The fpvOS backend (backends/ascent-f401/) is GPT-gated: do not install
//   until the live GPT has been read (see ../WRITE-PLAN.md E1).
import { ASCENT_TRANSPORT, ASCENT_PROTOCOL, deviceModeOf } from '../transports/ascent.js';
import { defineDevice, fpvosVersion } from './common.js';
import { FPVOS_PREPARE, FPVOS_TRANSFER, FPVOS_INSTALL, FPVOS_REBOOT_VERIFY } from '../stages/fpvos.js';
import { SEND_LOCATION } from '../stages/location.js';

import { parseFpvosBundle as parseBundle, bundleForBoard } from './fpvos-bundle.js';
export { isFpvosBundle } from './fpvos-bundle.js';

export const parseFpvosBundle = (bytes) => parseBundle(bytes, {
  board: 401, boardName: 'fpvOS AR9311 / Gnd401', restore: true, maxSize: 23462400,
  names: ['kernel.img', 'ascent-f401.dtb', 'rootfs.cpio.uboot'],
  limits: [0x600000, 0x60000, 0x1000000],
});

export const matchesFpvosAscentF401 = (info) => ['fpvOS updater', 'fpvOS AR9311 updater'].includes(info.name)
  && info.hardware === 'Gnd401' && info.serial === 'fpvos-ascent-f401' && info.status === 0;

export const FPVOS_ASCENT_F401 = defineDevice({
  meta: {
    // fpvOS and its recovery answer SSH here (root/root): fpvos-diag's report
    diagnostics: Object.freeze({ host: '192.168.3.1' }),
    id: 'fpvos-ascent-f401', name: 'Ascent Goggles CX10 · fpvOS', models: ['Ascent Goggles CX10 · fpvOS'],
    // fpvOS's serial port, and in bridge mode (fpvOS_usb) the AR8030's boot ROM,
    // then the running chip, the serial port kept with the updater on it.
    // Bridge-mode IDs are a proposal (see header): unverified on CX10.
    usb: [{ usbVendorId: 0x1d6b, usbProductId: 0x0104 }, { usbVendorId: 0x4152, usbProductId: 0x8030 },
      { usbVendorId: 0x1d6b, usbProductId: 0x8030 }],
    deviceVersion: () => null,
    // normal and bridge mode where the updater names its mode (fpvOS from
    // 2026.11 with fpvOS_usb); bridge lasts until the CX10 restarts
    deviceModes: (info) => deviceModeOf(info) !== null,
    bridgeKept: false,
    // stock's system stays on its bank, but fpvOS's kernel and device tree
    // replaced the shared ones and no copy is kept: a restoration bundle
    // from backups of those partitions (tools/fpvos-update --vendor-restore)
    stockReturn: 'restore',
    describe: (info) => ({ model: 'Caddx Ascent Goggles CX10', fpvos: true, firmware: fpvosVersion(info) }),
    identity: { matches: matchesFpvosAscentF401, normalMatches: (a, b) => matchesFpvosAscentF401(a) && matchesFpvosAscentF401(b) },
    image: { pattern: /\.fwu$/i, detect: (b) => bundleForBoard(b, 401), parse: parseFpvosBundle,
      columns: ['Component', 'Size', 'Offset', 'Update flag'],
      checks: (p) => [['Bundle SHA-256', p.sha256 ?? ''], ['Operation', p.kind === 1 ? 'Restore original stock kernel/DTB' : 'Install fpvOS']] },
    notices: { flash: 'Keep external DC power connected. Shared kernel/DTB writes are not power-loss atomic. Keep original partition backups and a working U-Boot RAM recovery path. Back to stock: choose Caddx\'s Ascent Goggles image of the stock version it ran before fpvOS; its kernel and device tree are restored.' },
  },
  transport: Object.freeze({ ...ASCENT_TRANSPORT, strictReplies: true,
    protocol: Object.freeze({ createSession: ASCENT_PROTOCOL.createSession, deviceMode: ASCENT_PROTOCOL.deviceMode }),
    timeouts: Object.freeze({ ...ASCENT_TRANSPORT.timeouts, connect: 30000, install: 15 * 60000 }) }),
  stages: { preflash: [FPVOS_PREPARE], flash: [FPVOS_TRANSFER, FPVOS_INSTALL], postflash: [FPVOS_REBOOT_VERIFY, SEND_LOCATION] },
});

// Registration (devices/index.js, next to FPVOS_AR9311):
//   import { FPVOS_ASCENT_F401 } from './fpvos-ascent-f401.js';
//   export const PROFILES = Object.freeze([ASCENT_AIR, ASCENT_VRX, FPVOS_AR9311,
//     FPVOS_ASCENT_F401, FPVOS_P1_AIR, FPVOS_P1_GND, FPVOS_STEADYDIGITAL, FPVOS_VRX_PRO]);
