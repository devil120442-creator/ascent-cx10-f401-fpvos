//go:build !windows

package main

// Host stubs so the packet/overlay logic builds and tests on Linux;
// the shipped program is Windows-only.

import (
	"fmt"
	"os/exec"
)

func hideConsole(cmd *exec.Cmd) {}

func runWindow(a *app) error {
	return fmt.Errorf("PC HUD live viewer is Windows-only")
}

func beepAlarm() {}

func screenSize() (int, int) { return 0, 0 }

func screenRefreshHz() int { return 60 }
