// cx10-record-diag: CX10 recording diagnostic (read-only).
//
// Background: lou-base r26 still does not record. The recordings dir is
// decided once at kestrel start by usr/bin/kestrel-gnd-run: SD rw-mounted
// at /mnt/sd and /mnt/sd/fpvos/recordings creatable (and on-card) ->
// --recordings /mnt/sd/fpvos/recordings, else /run/kestrel-gnd/no-sd/
// recordings with storage_ready=false. S45ar9311-sd mounts only when
// exactly one supported filesystem (vfat/exfat/ext4) exists on the card.
//
// SSH (192.168.3.1, root/root = public fpvOS default) collects mount
// state, partitions/blkid, dmesg mmc lines, kestrel cmdline (actual
// --recordings value), DVR settings, recordings listing and kestrel
// log recording lines. The only write is a 1MB test file inside the
// recordings dir, deleted immediately, and only when /mnt/sd is really
// rw-mounted (never into the RAM rootfs). Peer/pairing files are not
// read; no MAC/serial is printed. Sentinel-checked output, truncated
// reads auto-retried, connection failures retried.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type runner interface {
	run(cmd string) (string, error)
}

// runChecked wraps cmd with an end sentinel; SSH output over the CX10
// USB link truncates recurrently, so a missing sentinel means re-read.
// All commands here are read-only or self-cleaning, safe to repeat.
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
	return "", fmt.Errorf("output incomplete x5: %s", cmd)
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

type diagCmd struct{ key, title, cmd string }

var diagCmds = []diagCmd{
	{"sys", "model/date/uptime", "cat /proc/device-tree/model 2>/dev/null; echo; date; uptime"},
	{"mounts", "mounts /mnt/sd + df", "grep ' /mnt/sd ' /proc/mounts || echo 'NO /mnt/sd MOUNT'; echo ---; df -h /mnt/sd 2>&1; echo ---; mountpoint /mnt/sd 2>&1"},
	{"dirs", "ls -la /mnt/sd tree", "ls -la /mnt/sd 2>&1; echo ---; ls -la /mnt/sd/fpvos 2>&1; echo ---; ls -la /mnt/sd/fpvos/recordings 2>&1 | head -60"},
	{"blk", "block devices / blkid", "ls -l /dev/mmcblk* 2>&1; echo ---; command -v lsblk >/dev/null && lsblk 2>&1 || echo 'no lsblk'; echo ---; for d in /dev/mmcblk*; do echo \"== $d\"; blkid \"$d\" 2>&1; done; echo ---; cat /proc/partitions"},
	{"dmesg", "dmesg mmc/sd/exfat (last 50)", "dmesg 2>/dev/null | grep -iE 'mmc|exfat|vfat|ext4|sdhci|card' | tail -50"},
	{"kestrel", "kestrel ps + cmdline (--recordings)", "ps 2>/dev/null | grep -i kestrel | grep -v grep; echo ---; for p in /proc/[0-9]*/cmdline; do c=$(tr '\\0' ' ' < \"$p\" 2>/dev/null); case \"$c\" in *kestrel*) echo \"$p: $c\";; esac; done"},
	{"dvrconf", "receiver.conf DVR lines", "ls -l /var/lib/kestrel/receiver.conf 2>&1; grep -aiE 'dvr|cx10_dvr|record' /var/lib/kestrel/receiver.conf 2>&1 || echo 'no dvr/record lines (or file missing)'"},
	{"writetest", "write test 1MB (deleted after)", writeTestCmd},
	{"reclist", "recordings listing (max 50)", "echo '== /mnt/sd/fpvos/recordings'; ls -lat /mnt/sd/fpvos/recordings 2>&1 | head -51; echo \"count=$(ls /mnt/sd/fpvos/recordings 2>/dev/null | wc -l)\"; echo '== /run/kestrel-gnd/no-sd/recordings'; ls -lat /run/kestrel-gnd/no-sd/recordings 2>&1 | head -20"},
	{"klog", "kestrel log recording lines (last 50)", "ls -la /run/kestrel-gnd/ 2>&1; echo ---; grep -aiE 'record|dvr|screen-record|storage' /run/kestrel-gnd/current.log 2>/dev/null | tail -50; echo '--- tail current.log'; tail -30 /run/kestrel-gnd/current.log 2>/dev/null; echo '--- SD/kestrel in /var/log/messages'; grep -aE 'SD:|recording' /var/log/messages 2>/dev/null | tail -20"},
	{"radio", "/etc/default/ar9311-radio", "cat /etc/default/ar9311-radio 2>&1 || echo 'MISSING /etc/default/ar9311-radio'; ls /etc/default/ 2>&1"},
}

// Only write in the whole tool. Guarded: runs only when /mnt/sd is a
// real rw mount and the recordings dir already exists (no mkdir, so a
// missing dir is reported, not silently created). Refuses to touch a
// pre-existing test file. Always removes the file it created.
const writeTestCmd = `f=/mnt/sd/fpvos/recordings/.cx10-write-test; ` +
	`if ! awk '$2=="/mnt/sd" && $4 ~ /(^|,)rw(,|$)/{found=1} END{exit !found}' /proc/mounts; then echo 'WRITE_TEST=SKIP not-rw-mounted'; ` +
	`elif [ ! -d /mnt/sd/fpvos/recordings ]; then echo 'WRITE_TEST=SKIP recordings-dir-missing'; ` +
	`elif [ -e "$f" ]; then echo 'WRITE_TEST=SKIP test-file-already-exists'; ls -l "$f"; ` +
	`else dd if=/dev/zero of="$f" bs=1024 count=1024 2>&1; rc=$?; ls -l "$f" 2>&1; sync; rm -f "$f"; echo "WRITE_TEST_RC=$rc removed=$( [ -e "$f" ] && echo NO || echo yes)"; fi`

var (
	reMountSD = regexp.MustCompile(`(?m)^\S+ /mnt/sd (\S+) (\S+)`)
	reBlkType = regexp.MustCompile(`TYPE="(vfat|exfat|ext4)"`)
	reDFUse   = regexp.MustCompile(`(?m)(\d+)%\s+/mnt/sd\s*$`)
	reWriteRC = regexp.MustCompile(`WRITE_TEST_RC=(\d+)`)
	reRecArg  = regexp.MustCompile(`--recordings\s+(\S+)`)
)

// verdict turns the collected sections into a cause/fix summary.
// Lines carry [CODE] tags identical in both languages.
func verdict(out map[string]string) []string {
	var v []string
	mounts, blk, kestrel, wt := out["mounts"], out["blk"], out["kestrel"], out["writetest"]

	m := reMountSD.FindStringSubmatch(mounts)
	mountedRW := false
	if m == nil {
		v = append(v, vNoMount)
		nFS := len(reBlkType.FindAllString(blk, -1))
		switch {
		case nFS >= 2:
			v = append(v, fmt.Sprintf(vMultiFS, nFS))
		case regexp.MustCompile(`mmcblk[0-9]`).MatchString(blk):
			v = append(v, vNoFS)
		default:
			v = append(v, vNoCard)
		}
	} else if strings.HasPrefix(m[2], "ro") || strings.Contains(m[2], ",ro,") || strings.Contains(m[2], ",ro ") {
		v = append(v, vMountRO)
	} else {
		mountedRW = true
		v = append(v, vMountRW+" ("+m[1]+")")
	}
	if u := reDFUse.FindStringSubmatch(mounts); u != nil {
		if pct, _ := strconv.Atoi(u[1]); pct >= 99 {
			v = append(v, vFull)
		}
	}

	arg := reRecArg.FindStringSubmatch(kestrel)
	argOK := false
	switch {
	case arg == nil:
		v = append(v, vArgMissing)
	case strings.Contains(arg[1], "no-sd"):
		v = append(v, vArgNoSD)
	case arg[1] == "/mnt/sd/fpvos/recordings":
		argOK = true
		v = append(v, vArgSD)
	default:
		v = append(v, "[REC-DIR-OTHER] --recordings = "+arg[1])
	}

	writeOK := false
	switch {
	case strings.Contains(wt, "WRITE_TEST=SKIP"):
		v = append(v, vWriteSkip)
	default:
		if rc := reWriteRC.FindStringSubmatch(wt); rc != nil && rc[1] == "0" {
			writeOK = true
			v = append(v, vWriteOK)
		} else {
			v = append(v, vWriteFail)
		}
	}

	if mountedRW && argOK && writeOK {
		v = append(v, vAllStorageOK)
	}
	return v
}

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
	logName := filepath.Join(filepath.Dir(exe),
		"cx10-record-diag-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\n", logName)

	addr := net.JoinHostPort(host, "22")
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}
	// Connection retry: USB network may still be coming up.
	var client *ssh.Client
	deadline := time.Now().Add(120 * time.Second)
	for {
		client, err = ssh.Dial("tcp", addr, cfg)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			fmt.Fprintf(log, "%s (last err: %v)\n", msgNoConnect, err)
			return 1
		}
		fmt.Fprintf(log, "connect retry... (%v)\n", err)
		time.Sleep(2 * time.Second)
	}
	defer client.Close()
	r := sshRunner{client}

	outs := map[string]string{}
	for _, c := range diagCmds {
		fmt.Fprintf(log, "\n== %s\n$ %s\n", c.title, c.cmd)
		out, err := runChecked(r, c.cmd, log)
		if err != nil {
			fmt.Fprintf(log, "(failed: %v)\n", err)
			continue
		}
		outs[c.key] = out
		fmt.Fprint(log, out)
		if !strings.HasSuffix(out, "\n") {
			fmt.Fprintln(log)
		}
	}
	fmt.Fprintf(log, "\n== %s\n", msgVerdict)
	for _, line := range verdict(outs) {
		fmt.Fprintln(log, line)
	}
	fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
	return 0
}
