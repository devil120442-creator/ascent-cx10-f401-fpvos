package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestPrepareImagePatchesOnlyVersionByte(t *testing.T) {
	for _, patch := range []int{10, 17, 18} {
		img, name, err := prepareImage(patch)
		if err != nil {
			t.Fatal(err)
		}
		if img[16] != byte(patch) {
			t.Fatalf("patch %d: byte=%d", patch, img[16])
		}
		diff := 0
		for i := range img {
			if img[i] != baseImage[i] {
				diff++
				if i != 16 {
					t.Fatalf("patch %d: unexpected diff at %d", patch, i)
				}
			}
		}
		if patch == 10 && diff != 0 {
			t.Fatalf("patch 10 diff=%d", diff)
		}
		if patch != 10 && diff != 1 {
			t.Fatalf("patch %d diff=%d", patch, diff)
		}
		want := map[int]string{10: "Ascent_H_Sky_18_21_10.img", 17: "Ascent_H_Sky_18_21_17.img", 18: "Ascent_H_Sky_18_21_18.img"}[patch]
		if name != want {
			t.Fatalf("name=%s want %s", name, want)
		}
	}
	// Known-good downgrade image hashes from hardware-verified flashes.
	img17, _, _ := prepareImage(17)
	s := sha256.Sum256(img17)
	if hex.EncodeToString(s[:]) != "63548ca86f1f94d29fee482a5e193756d4c8f9c3db45fbf52e74773ad5e27d3a" {
		t.Fatal("17 image hash mismatch")
	}
	img18, _, _ := prepareImage(18)
	s = sha256.Sum256(img18)
	if hex.EncodeToString(s[:]) != "e6b1e975730f11e203d7d802a50d6d725581c58b39996d8af930f333f191c8b9" {
		t.Fatal("18 image hash mismatch")
	}
}

func TestStockPatch(t *testing.T) {
	base := deviceInfo{name: "Ascent_lite_plus", hardware: "FPV-Ascent-Sky-472-V1.3-1.1", detail: "OK"}
	for fw, want := range map[string]int{"Ascent_H_Sky_18_21_10": 10, "Ascent_H_Sky_18_21_17": 17, "Ascent_H_Sky_18_21_18": 18} {
		d := base
		d.firmware = fw
		got, err := stockPatch(d)
		if err != nil || got != want {
			t.Fatalf("%s: got %d err %v", fw, got, err)
		}
	}
	d := base
	d.firmware = "Ascent_H_Sky_18_21_17"
	d.detail = "normal mode"
	if _, err := stockPatch(d); err != errAlreadyFpvos {
		t.Fatalf("fpvOS: err=%v", err)
	}
	d = base
	d.firmware = "Ascent_H_Sky_18_21_99"
	if _, err := stockPatch(d); err == nil {
		t.Fatal("unknown version accepted")
	}
	d = deviceInfo{name: "Ascent", hardware: "FPV-Edu-Sky-V0.0-0.0", firmware: "Ascent_H_Sky_18_21_18", detail: "OK"}
	if got, err := stockPatch(d); err != nil || got != 18 {
		t.Fatalf("placeholder: got %d err %v", got, err)
	}
}

func TestFrameRoundTrip(t *testing.T) {
	p := &frameParser{}
	frames := p.push(encodeFrame(cmdFind, 7, []byte("hello")))
	if len(frames) != 1 || frames[0].cmd != cmdFind || frames[0].seq != 7 || !frames[0].crcOK ||
		!bytes.Equal(frames[0].payload, []byte("hello")) {
		t.Fatalf("frames=%+v", frames)
	}
}
