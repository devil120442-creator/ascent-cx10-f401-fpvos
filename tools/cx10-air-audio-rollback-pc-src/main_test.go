package main

import "testing"

func TestRollbackDefaults(t *testing.T) {
	if backupName != "kestrel-air.orig-phase2" { t.Fatal(backupName) }
}
