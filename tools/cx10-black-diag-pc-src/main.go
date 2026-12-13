// cx10-black-diag: CX10 r18-calib black-screen diagnostic (read-only).
//
// SSH (192.168.3.1, root/root = public fpvOS default) collects:
// i2c adapter/dev nodes, LCD bias regs (i2c-4 0x3e), panel ADC
// (i2c-1 0x54), hwmon in0/temp, DT vin props, kestrel panel log,
// dmesg vin/i2c lines, protemp/ADC regs via devmem READ only.
// No writes to the device. Sentinel-checked, truncated output
// auto re-read (read-only queries, safe to repeat).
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
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type runner interface {
	run(cmd string) (string, error)
}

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

var diagCmds = []struct{ title, cmd string }{
	{"model/uptime", "cat /proc/device-tree/model 2>/dev/null; echo; uptime; cat /proc/cmdline"},
	{"i2c dev nodes", "ls -l /dev/i2c-* 2>&1; ls /sys/bus/i2c/devices/ 2>&1; for d in /sys/bus/i2c/devices/i2c-*; do echo \"$d -> $(readlink -f $d/device 2>/dev/null)\"; done"},
	{"LCD bias i2c-4 0x3e", "i2cget -y 4 0x3e 0x00 2>&1; i2cget -y 4 0x3e 0x01 2>&1"},
	{"panel ADC i2c-1 0x54", "i2cget -y 1 0x54 0x00 w 2>&1"},
	{"hwmon", "for d in /sys/class/hwmon/hwmon*; do echo \"$d name=$(cat $d/name 2>/dev/null) in0=$(cat $d/in0_input 2>/dev/null) temp1=$(cat $d/temp1_input 2>/dev/null)\"; done"},
	{"DT vin props", "ls /proc/device-tree/soc/temperature@a108000/ 2>&1; od -An -tx1 /proc/device-tree/soc/temperature@a108000/artosyn,vin-channel 2>/dev/null || echo vin-channel MISSING; od -An -tx1 /proc/device-tree/soc/temperature@a108000/artosyn,vin-ratio-permille 2>/dev/null || echo vin-ratio MISSING"},
	{"backlight", "cat /sys/class/backlight/backlight/brightness 2>&1; ls /sys/class/drm/ 2>&1"},
	{"kestrel", "ps | grep -i kestrel | grep -v grep; grep -a \"panel:\" /run/kestrel-gnd/current.log 2>/dev/null | tail -5; tail -20 /run/kestrel-gnd/current.log 2>/dev/null"},
	{"dmesg vin/i2c/temp", "dmesg 2>/dev/null | grep -iE \"vin|ar9311_temp|protemp|i2c|designware\" | tail -30"},
	{"ADC regs devmem read-only a108000", "for o in 0x0 0x18 0x24 0x2c 0x38 0x200 0x210; do printf \"%s \" $o; devmem $((0xa108000 + o)) 32 2>&1; done"},
	{"S62 panel-fix", "ls -l /etc/init.d/S62* 2>&1; grep -a -iE \"panel-fix|bias|ADC\" /var/log/messages /run/kestrel-gnd/current.log 2>/dev/null | tail -20; ls /tmp/*panel* /run/*panel* 2>&1"},
	{"lsmod all", "lsmod 2>/dev/null; cat /proc/modules"},
	{"drm/backlight/gpio", "cat /sys/class/drm/card0-*/status 2>&1; cat /sys/class/drm/card0-*/modes 2>&1; for g in 17 19 20 68 105 106 107 108 109; do echo \"gpio$g=$(cat /sys/class/gpio/gpio$g/value 2>/dev/null || echo NA) dir=$(cat /sys/class/gpio/gpio$g/direction 2>/dev/null)\"; done"},
	{"persist settings", "ls -la /persist /mnt/sd/fpvos 2>&1 | head -40; grep -a -iE \"display|panel|brightness|video|mode|rotate\" /var/lib/kestrel/receiver.conf /persist/* /mnt/sd/fpvos/* 2>/dev/null | head -40"},
	{"dmesg drm/vo", "dmesg 2>/dev/null | grep -iE \"drm|vo_|bt1120|panel|gm8827|wave5|error|fail\" | tail -40"},
	{"modules temp/i2c", "lsmod 2>/dev/null | grep -iE \"temp|i2c\"; cat /proc/modules | grep -iE \"temp|i2c\""},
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
		"cx10-black-diag-"+time.Now().Format("20060102-150405")+".log")
	logFile, err := os.Create(logName)
	if err != nil {
		fmt.Fprintf(console, "log create failed: %v\n", err)
		return 1
	}
	defer logFile.Close()
	log := io.MultiWriter(console, logFile)
	fmt.Fprintf(log, "log: %s\n", logName)

	addr := net.JoinHostPort(host, "22")
	deadline := time.Now().Add(120 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(log, msgNoConnect)
			return 1
		}
		time.Sleep(2 * time.Second)
	}
	cfg := &ssh.ClientConfig{
		User:            "root",
		Auth:            []ssh.AuthMethod{ssh.Password("root")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}
	client, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		fmt.Fprintf(log, "SSH failed: %v\n", err)
		return 1
	}
	defer client.Close()
	r := sshRunner{client}

	for _, c := range diagCmds {
		fmt.Fprintf(log, "\n== %s\n$ %s\n", c.title, c.cmd)
		out, err := runChecked(r, c.cmd, log)
		if err != nil {
			fmt.Fprintf(log, "(failed: %v)\n", err)
			continue
		}
		fmt.Fprint(log, out)
		if !strings.HasSuffix(out, "\n") {
			fmt.Fprintln(log)
		}
	}
	fmt.Fprintf(log, "\n%s %s\n", msgDone, logName)
	return 0
}
