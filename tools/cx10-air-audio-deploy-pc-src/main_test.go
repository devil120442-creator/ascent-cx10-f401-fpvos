package main

import "testing"

func TestEmbeddedBinary(t *testing.T) {
	if len(kestrelAirBin) < 50000 {
		t.Fatalf("embedded kestrel-air too small: %d", len(kestrelAirBin))
	}
	if kestrelAirBin[0] != 0x7f || string(kestrelAirBin[1:4]) != "ELF" {
		t.Fatal("embedded binary is not ELF")
	}
	if len(sha256hex(kestrelAirBin)) != 64 {
		t.Fatal("sha256 hex length")
	}
}
