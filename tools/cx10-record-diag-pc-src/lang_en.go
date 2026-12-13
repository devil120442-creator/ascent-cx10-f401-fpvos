//go:build en

package main

const (
	msgTitle      = " CX10 recording diagnostic [English version] (read-only; test file written then deleted)"
	msgReadOnly   = " SSH collects SD mount/partitions/kestrel --recordings/DVR settings/log"
	msgPressEnter = "Press Enter to close..."
	msgNoConnect  = "Cannot connect: check USB cable/power and USB network driver; goggles must be booted into fpvOS"
	msgDone       = "Done, send back the log:"
	msgVerdict    = "Verdict summary (see sections above for evidence)"

	vNoMount      = "[SD-NOT-MOUNTED] /mnt/sd is not mounted -> recordings falls back to /run/kestrel-gnd/no-sd, storage_ready=false, UI should show Recording storage unavailable; recording impossible"
	vMultiFS      = "[SD-MULTI-FS] %d supported filesystems (vfat/exfat/ext4) found: S45ar9311-sd mounts only when exactly 1 exists -> back up and make the card a single exFAT partition"
	vNoFS         = "[SD-NO-FS] mmcblk device present but 0 supported filesystems: card unformatted or unsupported format (e.g. NTFS) -> back up and format as single exFAT partition"
	vNoCard       = "[SD-NO-CARD] No mmcblk device: card not detected -> reseat/replace card, clean contacts, check dmesg mmc lines"
	vMountRO      = "[SD-READONLY] /mnt/sd mounted ro (errors=remount-ro triggered, filesystem errors) -> back up, check/repair on PC or reformat exFAT"
	vMountRW      = "[SD-OK] /mnt/sd mounted rw"
	vArgNoSD      = "[REC-DIR-NOSD] kestrel --recordings points to no-sd: at kestrel start /mnt/sd/fpvos/recordings could not be created or a symlink points off-card (on_card check) -> check ls -la /mnt/sd/fpvos for symlink/read-only/corruption, fix then reboot (directory is decided only at kestrel start)"
	vArgSD        = "[REC-DIR-OK] kestrel --recordings = /mnt/sd/fpvos/recordings (correct)"
	vArgMissing   = "[KESTREL-NOT-RUNNING] No kestrel process/cmdline found: receiver not running, see kestrel log section"
	vWriteOK      = "[WRITE-OK] 1MB test write+sync+delete succeeded: SD write path OK"
	vWriteFail    = "[WRITE-FAIL] Test write failed, see errno above: No space left=card full; Read-only=read-only; Input/output error=card/contact hardware problem, replace card"
	vWriteSkip    = "[WRITE-SKIP] Write test not run (SD not rw-mounted or recordings dir missing); avoids writing into RAM rootfs and misjudging"
	vAllStorageOK = "[STORAGE-OK] Mount/directory/write all OK -> problem is not storage; check DVR settings section and kestrel log recording lines (setting off, arm auto-record conditions, encoder errors)"
	vFull         = "[SD-FULL?] df shows /mnt/sd near 100% used; delete old recordings or use a bigger card"
)
