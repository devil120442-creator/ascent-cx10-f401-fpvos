// cx10-usb-gallery-test v6: one-click auto test for the r97 USB
// gallery (MTP) switch. r91 was flashed and switched ON but no
// device appeared in Windows Explorer (2026-12-17). This tool
// splits the failure without manual Device Manager digging:
//   1. Windows PnP snapshot of VID_1D6B devices (0104 = USB
//      network NCM+ACM, 0105/0106/0107/0108/0109/010A/010B/010C/010D/010E/010F/0110/0111/0112/0113/0114/0115 = MTP gallery).
//   2. SSH (gallery OFF) fetch of /run/cx10-usb-gallery.log plus
//      gadget state, with sentinel + re-read on truncation.
//   3. 90 s PnP watch while the user toggles USB gallery ON,
//      detecting whether PID_0105/0106/0107/0108/0109/010A/010B/010C/010D/010E/010F/0110/0111/0112/0113/0114/0115 ever enumerates. r92 fell back
//      to OFF by itself (start failed and rolled back), so after
//      the watch it SSHes again: if the switch rolled back, the
//      network is back and /run/cx10-usb-gallery.fail names the
//      failing step. r93 then enumerated as WPD yet Explorer
//      showed no device and the menu could not switch back OFF,
//      so v3 also watches the OFF return (0105 gone, 0104 back,
//      SSH reachable) and fetches the persistent /persist log.
// Read-only on the goggles; one log beside the exe to send back.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type pnpDevice struct {
	InstanceID string
	Name       string
	Status     string
	Class      string
	PID        string
}

var pidRe = regexp.MustCompile(`(?i)VID_1D6B&PID_([0-9A-F]{4})`)

// parsePnP parses tab-separated Get-PnpDevice output lines:
// InstanceId \t FriendlyName \t Status \t Class
func parsePnP(out string) []pnpDevice {
	var devs []pnpDevice
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 1 {
			continue
		}
		d := pnpDevice{InstanceID: f[0]}
		if len(f) > 1 {
			d.Name = f[1]
		}
		if len(f) > 2 {
			d.Status = f[2]
		}
		if len(f) > 3 {
			d.Class = f[3]
		}
		if m := pidRe.FindStringSubmatch(d.InstanceID); m != nil {
			d.PID = strings.ToUpper(m[1])
		}
		devs = append(devs, d)
	}
	return devs
}

func queryPnP() ([]pnpDevice, string, error) {
	script := `Get-PnpDevice -PresentOnly | Where-Object { $_.InstanceId -match 'VID_1D6B' } | ForEach-Object { "$($_.InstanceId)` + "`t" + `$($_.FriendlyName)` + "`t" + `$($_.Status)` + "`t" + `$($_.Class)" }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	out, err := cmd.CombinedOutput()
	return parsePnP(string(out)), string(out), err
}

func hasMTP(devs []pnpDevice) bool {
	return hasPID(devs, "0105") || hasPID(devs, "0106") || hasPID(devs, "0107") || hasPID(devs, "0108") || hasPID(devs, "0109") || hasPID(devs, "010A") || hasPID(devs, "010B") || hasPID(devs, "010C") || hasPID(devs, "010D") || hasPID(devs, "010E") || hasPID(devs, "010F") || hasPID(devs, "0110") || hasPID(devs, "0111") || hasPID(devs, "0112") || hasPID(devs, "0113") || hasPID(devs, "0114") || hasPID(devs, "0115")
}

func hasPID(devs []pnpDevice, pid string) bool {
	for _, d := range devs {
		if d.PID == pid {
			return true
		}
	}
	return false
}

// verdict classifies the final PnP state.
func verdict(devs []pnpDevice, sawMTP bool) string {
	if sawMTP || hasMTP(devs) {
		return msgVerdictOK
	}
	if len(devs) == 0 {
		return msgVerdictNone
	}
	if hasPID(devs, "0104") {
		return msgVerdictOnlyNet
	}
	return msgVerdictUnknown
}

// queryPnPDetail dumps problem code / driver / service for every
// 1d6b device: status=OK class=WPD with no Explorer entry (r93/r94)
// needs the problem code and driver binding, not just presence.
// v6 (Dot): PresentOnly, and called again while gallery is ON --
// the v4 detail ran before the ON watch, so its 0105/0106/0107/0108/0109/010A/010B/010C/010D/010E/010F/0110/0111/0112/0113/0114/0115 rows
// were history, not the live driver state.
func queryPnPDetail() string {
	script := `Get-PnpDevice -PresentOnly | Where-Object { $_.InstanceId -match 'VID_1D6B' } | ForEach-Object { $d=$_; "== $($d.InstanceId) name=$($d.FriendlyName) status=$($d.Status) class=$($d.Class) present=$($d.Present)"; Get-PnpDeviceProperty -InstanceId $d.InstanceId -ErrorAction SilentlyContinue | Where-Object { $_.KeyName -match 'ProblemCode|ProblemStatus|Driver|Service|Manufacturer|BusReportedDeviceDesc|DeviceDesc|LocationInfo|ContainerId' } | ForEach-Object { "   $($_.KeyName) = $($_.Data)" } }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("PnP detail error: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

// queryDeviceParams dumps the registry Device Parameters of the
// MTP instance while ON: DeviceInterfaceGUIDs there proves the
// MS OS ext-prop GUID actually reached Windows (r97 identity
// change exists to force that re-query; r95 garbled GUID may be
// cached under PID 0106).
func queryDeviceParams() string {
	script := `Get-ChildItem 'HKLM:\SYSTEM\CurrentControlSet\Enum\USB' -ErrorAction SilentlyContinue | Where-Object { $_.PSChildName -match 'VID_1D6B&PID_01(0[5-9A-F]|1[0-9A-F])' } | ForEach-Object { Get-ChildItem $_.PSPath | ForEach-Object { "== $($_.PSChildName)"; $dp = Join-Path $_.PSPath 'Device Parameters'; if (Test-Path $dp) { Get-ItemProperty $dp | Format-List * | Out-String } else { "(no Device Parameters)" } } }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("Device Parameters error: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

// queryDisksVolumes dumps disks and volumes while ON: r104 bound
// USBSTOR status=OK yet Explorer showed no device, and PnP rows
// alone cannot separate "no disk arrived" (SCSI never ran) from
// "disk without a mounted volume/drive letter".
func queryDisksVolumes() string {
	script := `Get-Disk -ErrorAction SilentlyContinue | Format-Table Number,FriendlyName,BusType,Size,PartitionStyle,OperationalStatus -AutoSize | Out-String; Get-Volume -ErrorAction SilentlyContinue | Format-Table DriveLetter,FileSystemLabel,FileSystem,Size,HealthStatus -AutoSize | Out-String`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("Disks/Volumes error: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

const sshCmd = `echo MODEL=$(cat /sys/firmware/devicetree/base/model 2>/dev/null); ` +
	`echo MARKER=$([ -e /run/cx10-usb-gallery.on ] && echo on || echo off); ` +
	`echo FAIL_STEP=$(cat /run/cx10-usb-gallery.fail 2>/dev/null); ` +
	`echo UDC=$(cat /sys/kernel/config/usb_gadget/fpvos/UDC 2>/dev/null); ` +
	`echo IDPRODUCT=$(cat /sys/kernel/config/usb_gadget/fpvos/idProduct 2>/dev/null); ` +
	`echo CLASS=$(cat /sys/kernel/config/usb_gadget/fpvos/bDeviceClass 2>/dev/null); ` +
	`echo PRODUCT=$(cat /sys/kernel/config/usb_gadget/fpvos/strings/0x409/product 2>/dev/null); ` +
	`echo CONFIG_LINKS=$(ls /sys/kernel/config/usb_gadget/fpvos/configs/c.1/ 2>/dev/null | tr '\n' ' '); ` +
	`echo OS_DESC_USE=$(cat /sys/kernel/config/usb_gadget/fpvos/os_desc/use 2>/dev/null) QW=$(cat /sys/kernel/config/usb_gadget/fpvos/os_desc/qw_sign 2>/dev/null) VENDOR=$(cat /sys/kernel/config/usb_gadget/fpvos/os_desc/b_vendor_code 2>/dev/null); ` +
	`echo UDC_STATE=$(cat /sys/class/udc/8000000.usb/state 2>/dev/null) SPEED=$(cat /sys/class/udc/8000000.usb/current_speed 2>/dev/null); ` +
	`echo DAEMON_PID=$(cat /run/cx10-usb-gallery.pid 2>/dev/null); ` +
	`ps w 2>/dev/null | grep -i gallery | grep -v grep; ` +
	`echo ---GALLERY-LOG---; cat /run/cx10-usb-gallery.log 2>/dev/null; ` +
	`echo ---COPY-OPS---; grep -E 'op (1009|101b|95c1)|send |sent |bulk write failed|transport failed|cancel|short send|response op' /persist/cx10-usb-gallery.log 2>/dev/null | tail -40; ` +
	`echo ---MSC-OPS---; grep -E 'cx10-gallery-msc:|gallery watcher' /persist/cx10-usb-gallery.log 2>/dev/null | tail -400; ` +
	`echo ---PERSIST-LOG-TAIL---; tail -c 20000 /persist/cx10-usb-gallery.log 2>/dev/null; echo; ` +
	`echo ---DMESG-USB---; dmesg 2>/dev/null | grep -iE 'dwc2|gadget|functionfs|ffs|mtp' | tail -30; ` +
	`echo CX10-GALLERY-TEST-END`

func fetchSSH(host string) (string, error) {
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		client, err := ssh.Dial("tcp", net.JoinHostPort(host, "22"), cfg)
		if err != nil {
			lastErr = err
			continue
		}
		sess, err := client.NewSession()
		if err != nil {
			lastErr = err
			client.Close()
			continue
		}
		out, err := sess.CombinedOutput(sshCmd)
		sess.Close()
		client.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if !strings.Contains(string(out), "CX10-GALLERY-TEST-END") {
			// SSH output over CX10 USB truncates; re-read.
			lastErr = fmt.Errorf("truncated output, retrying")
			continue
		}
		return string(out), nil
	}
	return "", lastErr
}

func main() {
	host := flag.String("host", "192.168.3.1", "goggles address")
	watchSec := flag.Int("watch", 90, "seconds to watch for MTP enumeration")
	flag.Parse()

	exe, _ := os.Executable()
	logPath := filepath.Join(filepath.Dir(exe),
		"cx10-usb-gallery-test-v20-"+time.Now().Format("20060102-150405")+".log")
	lf, err := os.Create(logPath)
	if err != nil {
		lf = os.Stdout
		logPath = "(stdout)"
	}
	out := io.MultiWriter(os.Stdout, lf)
	say := func(format string, args ...any) {
		fmt.Fprintf(out, format+"\n", args...)
	}

	say("%s", msgTitle)
	say("%s", msgIntro)
	say("")

	say("%s", msgPhasePnP)
	devs, raw, err := queryPnP()
	if err != nil {
		say("Get-PnpDevice error: %v\n%s", err, raw)
	}
	if len(devs) == 0 {
		say("(none)")
	}
	for _, d := range devs {
		say("  %s  name=%q status=%s class=%s", d.InstanceID, d.Name, d.Status, d.Class)
	}
	if detail := queryPnPDetail(); detail != "" {
		say("%s", detail)
	}
	say("")

	say("%s", msgPhaseSSH)
	if sshOut, err := fetchSSH(*host); err != nil {
		say(msgSSHFail, err)
	} else {
		say("%s", strings.TrimRight(sshOut, "\n"))
	}
	say("")

	say("%s", msgWatch)
	start := time.Now()
	sawMTP := hasMTP(devs)
	deadline := start.Add(time.Duration(*watchSec) * time.Second)
	for !sawMTP && time.Now().Before(deadline) {
		time.Sleep(2 * time.Second)
		devs, _, err = queryPnP()
		if err == nil && hasMTP(devs) {
			sawMTP = true
			say(msgWatchFound, time.Since(start).Round(time.Second))
			for _, d := range devs {
				say("  %s  name=%q status=%s class=%s", d.InstanceID, d.Name, d.Status, d.Class)
			}
			say("%s", msgPhasePnPOn)
			if detail := queryPnPDetail(); detail != "" {
				say("%s", detail)
			}
			if dp := queryDeviceParams(); dp != "" {
				say("== Device Parameters (registry, ON)\n%s", dp)
			}
			if dv := queryDisksVolumes(); dv != "" {
				say("== Disks/Volumes (ON)\n%s", dv)
			}
		}
	}
	if !sawMTP {
		devs, _, _ = queryPnP()
		say("%s", msgWatchNone)
		if len(devs) == 0 {
			say("(no 1d6b device present)")
		}
		for _, d := range devs {
			say("  %s  name=%q status=%s class=%s", d.InstanceID, d.Name, d.Status, d.Class)
		}
	}
	say("")
	// r94: watch the OFF return too. r93 enumerated as WPD but
	// Explorer showed nothing and OFF would not take; the log
	// must prove 0105 leaves, 0104 returns and SSH answers.
	say("%s", msgWatchOff)
	offStart := time.Now()
	offDeadline := offStart.Add(90 * time.Second)
	offOK := false
	for time.Now().Before(offDeadline) {
		devs, _, err = queryPnP()
		if err == nil && !hasMTP(devs) && hasPID(devs, "0104") {
			offOK = true
			say(msgWatchOffFound, time.Since(offStart).Round(time.Second))
			break
		}
		time.Sleep(2 * time.Second)
	}
	if !offOK {
		devs, _, _ = queryPnP()
		say("%s", msgWatchOffNone)
		for _, d := range devs {
			say("  %s  name=%q status=%s class=%s", d.InstanceID, d.Name, d.Status, d.Class)
		}
	}
	say("")
	say("%s", msgPhaseSSH2)
	if sshOut, err := fetchSSH(*host); err != nil {
		say(msgSSHFail, err)
	} else {
		say("%s", strings.TrimRight(sshOut, "\n"))
	}
	say("")
	say("== %s", msgVerdict)
	say("%s", verdict(devs, sawMTP))
	say("")
	say("%s %s", msgDone, logPath)
	if lf != os.Stdout {
		lf.Close()
	}
	fmt.Print(msgPressEnter)
	bufio.NewReader(os.Stdin).ReadString('\n')
}
