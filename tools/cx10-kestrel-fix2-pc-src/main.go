// cx10-kestrel-fix2: kestrel segfault (signal 11) repair v2.
//
// Diag2 2026-12-13: SD not mounted (/mnt/sd/fpvos missing, no sd in
// mount), /var/lib/kestrel empty, paired none (v1 moved the whole
// /mnt/sd/fpvos/kestrel dir aside; /var/lib/kestrel pointed at it),
// /persist only radio-fw. Kestrel signal 11 after every handshake.
//
// v2: (1) inspect SD block devices + dmesg mmc, mount the card
// (S45ar9311-sd first, then manual exfat/vfat/ext4; never format),
// (2) stop kestrel, restore the v1 backup settings (receiver/ui/peer)
// to their original place, fix the /var/lib/kestrel symlink,
// (3) seed minimal default receiver.conf/ui.conf only for files still
// missing (defaults from kestrel-gnd-src: Settings load = code
// defaults when absent, UiPreferences struct defaults),
// (4) restart kestrel and verify: no new signal=11 in current.log,
// HUD_PROCESS present, kestrel pid stable across polls.
// All remote scripts are idempotent, so the sentinel retry on SSH
// truncation is safe to repeat.
package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type runner interface{ run(cmd string) (string, error) }

func runChecked(r runner, cmd string, log io.Writer) (string, error) {
	wrapped := "{ " + cmd + ";}; echo __CX10_END_RC=$?"
	for attempt := 1; attempt <= 5; attempt++ {
		out, err := r.run(wrapped)
		if idx := strings.LastIndex(out, "__CX10_END_RC="); idx >= 0 {
			return out[:idx], nil
		}
		fmt.Fprintf(log, "retry %d (err=%v)\n", attempt, err)
		time.Sleep(600 * time.Millisecond)
	}
	return "", fmt.Errorf("output incomplete x5")
}

// runScript sends a shell script base64-encoded (no quoting hazards).
func runScript(r runner, name, script string, log io.Writer) (string, error) {
	enc := base64.StdEncoding.EncodeToString([]byte(script))
	cmd := "echo " + enc + " | base64 -d > /tmp/cx10-fix2-" + name + ".sh && sh /tmp/cx10-fix2-" + name + ".sh 2>&1"
	fmt.Fprintf(log, "\n== %s\n", name)
	out, err := runChecked(r, cmd, log)
	if err != nil {
		return out, err
	}
	fmt.Fprint(log, out)
	if !strings.HasSuffix(out, "\n") {
		fmt.Fprintln(log)
	}
	return out, nil
}

type sshRunner struct{ client *ssh.Client }

func (s sshRunner) run(cmd string) (string, error) {
	sess, err := s.client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	var buf bytes.Buffer
	sess.Stdout = &buf
	sess.Stderr = &buf
	err = sess.Run(cmd)
	return buf.String(), err
}

func connect(host string) (*ssh.Client, error) {
	addr := net.JoinHostPort(host, "22")
	deadline := time.Now().Add(120 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("no connect")
		}
		time.Sleep(2 * time.Second)
	}
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}
	for i := 0; i < 20; i++ {
		client, err := ssh.Dial("tcp", addr, cfg)
		if err == nil {
			return client, nil
		}
		time.Sleep(3 * time.Second)
	}
	return nil, fmt.Errorf("ssh failed")
}

// --- remote scripts -------------------------------------------------

const diagScript = `#!/bin/sh
echo "MODEL=$(cat /proc/device-tree/model 2>/dev/null)"
echo "-- block devices"
ls -la /dev/mmcblk* 2>&1
for b in /sys/class/block/mmcblk*; do
  [ -e "$b" ] || continue
  echo "BLOCK ${b##*/} partition=$(cat $b/partition 2>/dev/null) type=$(cat $b/device/type 2>/dev/null) size_sectors=$(cat $b/size 2>/dev/null) path=$(readlink -f $b)"
done
echo "-- mmc hosts"
for h in /sys/class/mmc_host/mmc*; do
  [ -e "$h" ] || continue
  echo "HOST ${h##*/} -> $(readlink -f $h)"
  ls "$h" 2>/dev/null
done
echo "-- blkid"
blkid 2>&1 | head -20
echo "-- mounts"
mount
echo "-- state dirs"
ls -la /mnt/sd /mnt/sd/fpvos /var/lib /var/lib/kestrel /persist /persist/fpvos 2>&1
echo "var-lib-kestrel-link=$(readlink /var/lib/kestrel 2>/dev/null)"
echo "-- init scripts (sd/kestrel/state)"
ls /etc/init.d/ 2>/dev/null | grep -iE 'sd|kestrel|state'
echo "-- kestrel now"
ps | grep -i kestrel | grep -v grep
tail -5 /run/kestrel-gnd/current.log 2>/dev/null
echo "-- dmesg mmc/sd"
dmesg 2>/dev/null | grep -iE 'mmc[0-9]|mmcblk|sd card|exfat|vfat|dw_mci' | tail -40
echo DIAG_DONE
`

const mountScript = `#!/bin/sh
# Mount the removable SD only. Never format or repair the card.
if mountpoint -q /mnt/sd 2>/dev/null; then
  echo "SD_MOUNTED=already"
  mount | grep ' /mnt/sd '
  ls -la /mnt/sd/fpvos 2>&1 | head -20
  exit 0
fi
if [ -x /etc/init.d/S45ar9311-sd ]; then
  echo "-- trying /etc/init.d/S45ar9311-sd start"
  /etc/init.d/S45ar9311-sd start 2>&1
  sleep 1
fi
if mountpoint -q /mnt/sd 2>/dev/null; then
  echo "SD_MOUNTED=s45"
  mount | grep ' /mnt/sd '
  ls -la /mnt/sd/fpvos 2>&1 | head -20
  exit 0
fi
echo "-- manual mount attempt"
for m in artosyn_gpio gpio-regulator mmc_block dw_mci-artosyn exfat vfat ext4; do
  modprobe $m 2>/dev/null && echo "modprobe $m ok"
done
sleep 2
card=""
for b in /sys/class/block/mmcblk*; do
  [ -e "$b" ] || continue
  [ -e "$b/partition" ] && continue
  [ "$(cat $b/device/type 2>/dev/null)" = "SD" ] || continue
  case "$(readlink -f $b)" in
    */1c00000.mmc/mmc_host/*) card=${b##*/} ;;
    *) [ -z "$card" ] && card=${b##*/} ;;
  esac
done
echo "SD_CARD=$card"
if [ -z "$card" ]; then
  echo "SD_MOUNTED=no-card"
  ls -la /dev/mmcblk* 2>&1
  dmesg 2>/dev/null | grep -iE 'mmc1|mmcblk' | tail -20
  exit 0
fi
blkid "/dev/$card" >/dev/null 2>&1
devices=""
for p in /sys/class/block/$card/${card}p*; do
  [ -f "$p/partition" ] || continue
  devices="$devices /dev/${p##*/}"
done
[ -n "$devices" ] || devices="/dev/$card"
echo "SD_PARTITIONS=$devices"
sel=""; seltype=""
for d in $devices; do
  t=$(blkid "$d" 2>/dev/null | sed -n 's/.* TYPE="\([^"]*\)".*/\1/p')
  echo "PART $d type=$t"
  case "$t" in
    exfat) sel=$d; seltype=$t ;;
    vfat|ext4) [ -z "$sel" ] && { sel=$d; seltype=$t; } ;;
  esac
done
if [ -z "$sel" ]; then
  echo "SD_MOUNTED=no-supported-fs"
  exit 0
fi
mkdir -p /mnt/sd
opts="rw,noatime,nodev,nosuid"
case "$seltype" in
  vfat)  opts="$opts,umask=0077,utf8=1,errors=remount-ro" ;;
  exfat) opts="$opts,umask=0077,errors=remount-ro" ;;
  ext4)  opts="$opts,errors=remount-ro" ;;
esac
echo "mount -t $seltype -o $opts $sel /mnt/sd"
if mount -t "$seltype" -o "$opts" "$sel" /mnt/sd 2>&1; then
  mkdir -p /mnt/sd/fpvos 2>/dev/null
  echo "SD_MOUNTED=manual $sel $seltype"
else
  echo "SD_MOUNTED=mount-failed $sel $seltype"
  dmesg 2>/dev/null | tail -20
fi
mount | grep ' /mnt/sd '
ls -la /mnt/sd/fpvos 2>&1 | head -20
`

const stopScript = `#!/bin/sh
for s in /etc/init.d/S*kestrel-gnd; do
  if [ -x "$s" ]; then echo "-- $s stop"; "$s" stop 2>&1; fi
done
i=0
while ps | grep -q '[k]estrel-gnd-supervise'; do
  i=$((i+1))
  if [ $i -gt 10 ]; then
    pid=$(cat /run/kestrel-gnd/pid 2>/dev/null)
    echo "supervise still up, kill pid=$pid"
    [ -n "$pid" ] && kill $pid 2>/dev/null
    sleep 2
    break
  fi
  sleep 1
done
ps | grep -i kestrel | grep -v grep
echo KESTREL_STOPPED
`

// Seed contents: code defaults from kestrel-gnd-src.
// receiver.conf: Settings::load treats a missing file/key as the
// Setting default; ascent_screen_* defaults are 1080/60
// (display/settings.hpp). Everything else stays at its code default.
// ui.conf: store_preferences format with UiPreferences defaults
// (hud/lvgl/model.hpp, preferences.cpp).
const seedReceiver = "# cx10-kestrel-fix2 seed: code defaults (kestrel-gnd-src)\n" +
	"ascent_screen_height: 1080\n" +
	"ascent_screen_hz: 60\n"

const seedUI = "KESTREL_UI_SETTINGS=1\n" +
	"theme=0\nfps=60\ndetails=1\nrepeat=1\nhud=1\nper_cell=1\nclock=0\n" +
	"bf_osd=0\ndebug=0\ndynamic=0\nui_scale=10\nlink_edge_warning=1\n" +
	"fps_counter=0\nbattery=0\nbattery_cells=0\n"

func restoreScript() string {
	return `#!/bin/sh
# Restore v1 backup settings; seed defaults only for missing files.
# Never overwrites an existing file, never deletes anything.
sdrw=no
if mountpoint -q /mnt/sd 2>/dev/null && awk '$2 == "/mnt/sd" && $4 ~ /(^|,)rw(,|$)/ { f=1 } END { exit !f }' /proc/mounts; then
  sdrw=yes
fi
echo "SD_RW=$sdrw"
if [ "$sdrw" = yes ]; then
  target=/mnt/sd/fpvos/kestrel
else
  target=/var/lib/kestrel
  echo "WARNING: SD not mounted rw; settings go to RAM state dir (temporary)"
fi
echo "TARGET=$target"
backup=""
if [ "$sdrw" = yes ]; then
  for pat in '/mnt/sd/fpvos/kestrel.bak-*' '/mnt/sd/fpvos/backup-*/sd-kestrel' '/mnt/sd/fpvos/backup-*/kestrel'; do
    for d in $(ls -dt $pat 2>/dev/null); do
      if [ -f "$d/peer" ] || [ -f "$d/receiver.conf" ] || [ -f "$d/ui.conf" ]; then
        backup=$d; break 2
      fi
    done
  done
fi
if [ -n "$backup" ]; then
  echo "BACKUP_USED=$backup"
  ls -la "$backup"
  case "$backup" in
    /mnt/sd/fpvos/kestrel.bak-*)
      if [ ! -e "$target" ]; then
        mv "$backup" "$target" && echo "RESTORED=moved-back $backup -> $target"
        backup=$target
      fi
      ;;
  esac
  mkdir -p "$target"
  for f in peer receiver.conf ui.conf screen-clock-ppb persistent receiver.conf.bak-r5; do
    if [ -f "$backup/$f" ] && [ ! -f "$target/$f" ]; then
      cp -a "$backup/$f" "$target/$f" && echo "copied $f"
    fi
  done
  if [ -d "$backup/ssh" ] && [ ! -d "$target/ssh" ]; then
    cp -a "$backup/ssh" "$target/ssh" && echo "copied ssh/"
  fi
else
  echo "NO_BACKUP"
  mkdir -p "$target"
fi
seeded=""
if [ ! -f "$target/receiver.conf" ]; then
  cat > "$target/receiver.conf" <<'CX10SEED'
` + seedReceiver + `CX10SEED
  seeded="$seeded receiver.conf"
fi
if [ ! -f "$target/ui.conf" ]; then
  cat > "$target/ui.conf" <<'CX10SEED'
` + seedUI + `CX10SEED
  seeded="$seeded ui.conf"
fi
echo "SEEDED=$seeded"
if [ "$sdrw" = yes ]; then
  mkdir -p "$target/ssh" /mnt/sd/fpvos/recordings
  touch "$target/persistent" 2>/dev/null
  if [ -L /var/lib/kestrel ]; then
    if [ "$(readlink /var/lib/kestrel)" != "$target" ]; then
      ln -sfn "$target" /var/lib/kestrel && echo "symlink fixed -> $target"
    else
      echo "symlink ok -> $target"
    fi
  elif [ -d /var/lib/kestrel ]; then
    if [ -z "$(ls -A /var/lib/kestrel 2>/dev/null)" ]; then
      rmdir /var/lib/kestrel && ln -s "$target" /var/lib/kestrel && echo "empty dir replaced by symlink -> $target"
    else
      echo "WARNING: /var/lib/kestrel is a non-empty real dir; copying settings into it too"
      for f in peer receiver.conf ui.conf screen-clock-ppb persistent; do
        [ -f "$target/$f" ] && [ ! -f "/var/lib/kestrel/$f" ] && cp -a "$target/$f" "/var/lib/kestrel/$f" && echo "copied-to-varlib $f"
      done
    fi
  else
    ln -s "$target" /var/lib/kestrel && echo "symlink created -> $target"
  fi
fi
sync
echo "-- final state"
ls -la /var/lib/kestrel "$target" 2>&1
echo "peer_bytes=$(wc -c < "$target/peer" 2>/dev/null || echo none)"
head -5 "$target/receiver.conf" "$target/ui.conf" 2>&1
peer=no; [ -s "$target/peer" ] && peer=yes
recv=no; [ -f "$target/receiver.conf" ] && recv=yes
ui=no; [ -f "$target/ui.conf" ] && ui=yes
echo "RESTORE_DONE peer=$peer receiver=$recv ui=$ui"
`
}

const startScript = `#!/bin/sh
started=no
for s in /etc/init.d/S*kestrel-gnd; do
  if [ -x "$s" ]; then echo "-- $s start"; "$s" start 2>&1 && started=yes; fi
done
if [ "$started" = no ] && ! ps | grep -q '[k]estrel-gnd-supervise'; then
  echo "-- starting supervise directly"
  mkdir -p /run/kestrel-gnd
  /usr/sbin/kestrel-gnd-supervise /run/kestrel-gnd /usr/bin/kestrel-gnd-run >/dev/null 2>&1 &
fi
sleep 2
ps | grep -i kestrel | grep -v grep
echo KESTREL_STARTED
`

const verifyCmd = "echo SIG11=$(grep -c 'signal=11' /run/kestrel-gnd/current.log 2>/dev/null); " +
	"grep HUD_PROCESS /run/kestrel-gnd/current.log 2>/dev/null | tail -1; " +
	"cat /run/kestrel-gnd/status 2>/dev/null; " +
	"ps | grep -E '[k]estrel-gnd|[k]estrel-hud'; " +
	"tail -8 /run/kestrel-gnd/current.log 2>/dev/null"

// --- verdict --------------------------------------------------------

type sample struct {
	sig11  int
	hud    bool
	pids   string // sorted kestrel pids, supervise excluded
	raw    string
}

func parseSample(out string) sample {
	s := sample{raw: out, sig11: -1}
	var pids []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "SIG11=") {
			if n, err := strconv.Atoi(strings.TrimSpace(line[6:])); err == nil {
				s.sig11 = n
			}
		}
		if strings.Contains(line, "HUD_PROCESS") {
			s.hud = true
		}
		if (strings.Contains(line, "kestrel-gnd") || strings.Contains(line, "kestrel-hud")) &&
			!strings.Contains(line, "supervise") && !strings.Contains(line, "grep") {
			if f := strings.Fields(line); len(f) > 0 {
				if _, err := strconv.Atoi(f[0]); err == nil {
					pids = append(pids, f[0])
				}
			}
		}
	}
	s.pids = strings.Join(pids, ",")
	return s
}

// verdict: pass only if no new signal=11, HUD started, and the same
// kestrel pid(s) survive the last two polls.
func verdict(samples []sample) bool {
	if len(samples) < 2 {
		return false
	}
	for _, s := range samples {
		if s.sig11 > 0 {
			return false
		}
	}
	last, prev := samples[len(samples)-1], samples[len(samples)-2]
	return last.sig11 == 0 && last.hud && last.pids != "" && last.pids == prev.pids
}

func marker(out, key string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key+"=") {
			return strings.TrimSpace(line[len(key)+1:])
		}
	}
	return ""
}

// --- main -----------------------------------------------------------

func main() {
	host := flag.String("host", "192.168.3.1", "device address")
	flag.Parse()
	code := run(*host, os.Stdout)
	fmt.Println(msgPressEnter)
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(code)
}

func run(host string, console io.Writer) int {
	fmt.Fprintln(console, "========================================")
	fmt.Fprintln(console, msgTitle)
	fmt.Fprintln(console, msgReadOnly)
	fmt.Fprintln(console, "========================================")
	exe, _ := os.Executable()
	ts := time.Now().Format("20060102-150405")
	logName := filepath.Join(filepath.Dir(exe), "cx10-kestrel-fix2-"+ts+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\n", logName)

	client, err := connect(host)
	if err != nil {
		fmt.Fprintln(log, msgNoConnect)
		return 1
	}
	defer client.Close()
	r := sshRunner{client}

	diag, err := runScript(r, "diag", diagScript, log)
	if err != nil || !strings.Contains(diag, "DIAG_DONE") {
		fmt.Fprintln(log, msgStepFail+" diag")
		return 1
	}
	model := marker(diag, "MODEL")
	if !strings.Contains(model, "AR9311") && !strings.Contains(model, "Goggles") {
		fmt.Fprintf(log, "%s model=%q\n", msgWrongDevice, model)
		return 1
	}

	mountOut, err := runScript(r, "mount-sd", mountScript, log)
	if err != nil {
		fmt.Fprintln(log, msgStepFail+" mount-sd")
		return 1
	}
	sdState := marker(mountOut, "SD_MOUNTED")
	fmt.Fprintf(log, "\n%s SD_MOUNTED=%s\n", msgSD, sdState)

	if _, err := runScript(r, "stop-kestrel", stopScript, log); err != nil {
		fmt.Fprintln(log, msgStepFail+" stop-kestrel")
		return 1
	}
	restoreOut, err := runScript(r, "restore", restoreScript(), log)
	if err != nil || !strings.Contains(restoreOut, "RESTORE_DONE") {
		fmt.Fprintln(log, msgStepFail+" restore")
		return 1
	}
	if b := marker(restoreOut, "BACKUP_USED"); b != "" {
		fmt.Fprintf(log, "%s %s\n", msgRestored, b)
	} else {
		fmt.Fprintln(log, msgNoBackup)
	}
	if s := marker(restoreOut, "SEEDED"); s != "" {
		fmt.Fprintf(log, "%s%s\n", msgSeeded, s)
	}

	if _, err := runScript(r, "start-kestrel", startScript, log); err != nil {
		fmt.Fprintln(log, msgStepFail+" start-kestrel")
		return 1
	}

	var samples []sample
	for i := 0; i < 6; i++ {
		time.Sleep(10 * time.Second)
		out, err := runChecked(r, verifyCmd, log)
		if err != nil {
			fmt.Fprintf(log, "\n== verify %d (failed: %v)\n", i+1, err)
			continue
		}
		fmt.Fprintf(log, "\n== verify %d\n%s", i+1, out)
		samples = append(samples, parseSample(out))
		if verdict(samples) && len(samples) >= 3 {
			break
		}
	}
	ok := verdict(samples)
	if ok {
		fmt.Fprintln(log, "\n"+msgOK)
	} else {
		fmt.Fprintln(log, "\n"+msgStillCrash)
	}
	fmt.Fprintf(log, "%s %s\n", msgDone, logName)
	if !ok {
		return 1
	}
	return 0
}
