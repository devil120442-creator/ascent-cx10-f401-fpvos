package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const wantFirmwareSHA256 = "5fb37d28e73e9975c61e93c34817d2eb5fc5031f3b10e932f6042454b491d302"
const wantFirmwareSize = 19657861

func TestEmbeddedWebFiles(t *testing.T) {
	// index.html / app.js 引用的關鍵檔案必須都在內嵌清單裡。
	required := []string{
		"web/index.html",
		"web/app.js",
		"web/flasher.js",
		"web/firmware.js",
		"web/archive.js",
		"web/checksum.js",
		"web/xz.js",
		"web/lzo.js",
		"web/zones.js",
		"web/location.js",
		"web/prepare-support.js",
		"web/devices/index.js",
		"web/devices/ascent-f401.js",
		"web/devices/fpvos-ascent-f401.js",
		"web/devices/ascent-vrx.js",
		"web/devices/ascent-air.js",
		"web/devices/common.js",
		"web/devices/fpvos-ar9311.js",
		"web/devices/fpvos-bundle.js",
		"web/devices/fpvos-p1-air.js",
		"web/devices/fpvos-p1-gnd.js",
		"web/devices/fpvos-steadydigital.js",
		"web/devices/fpvos-vrx-pro.js",
		"web/stages/ascent.js",
		"web/stages/cx10-bootstrap.js",
		"web/stages/ar9311-bootstrap.js",
		"web/stages/fpvos.js",
		"web/stages/location.js",
		"web/stages/p1-bootstrap.js",
		"web/stages/vrx-stock-restore.js",
		"web/stages/vrx-unlock.js",
		"web/transports/ascent.js",
		"web/transports/web-serial.js",
		"web/transports/p1-hid.js",
		"web/fonts/ChakraPetch-Medium.ttf",
		"web/fonts/ChakraPetch-SemiBold.ttf",
		"web/assets/ascent-f401-updater/v1/manifest.json",
		"web/assets/ascent-f401-updater/v1/bootstrap.sh",
		"web/assets/ascent-f401-updater/v1/fpvos-update",
		"web/assets/ar9311-updater/v3/manifest.json",
		"web/assets/ar9311-updater/v3/bootstrap.sh",
		"web/assets/ar9311-updater/v3/fpvos-update-ar9311",
	}
	for _, name := range required {
		if _, err := fs.Stat(webFS, name); err != nil {
			t.Errorf("missing embedded file %s: %v", name, err)
		}
	}
	// 非執行必需的目錄不應被內嵌。
	for _, name := range []string{"web/test", "web/tools", "web/docs"} {
		if _, err := fs.Stat(webFS, name); err == nil {
			t.Errorf("unexpected embedded dir %s", name)
		}
	}
}

func TestFirmwareHash(t *testing.T) {
	b, err := firmwareBytes()
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != wantFirmwareSize {
		t.Errorf("firmware size = %d, want %d", len(b), wantFirmwareSize)
	}
	sha := sha256.Sum256(b)
	if got := hex.EncodeToString(sha[:]); got != wantFirmwareSHA256 {
		t.Errorf("firmware sha256 = %s, want %s", got, wantFirmwareSHA256)
	}
}

func TestCatalog(t *testing.T) {
	raw, err := catalogJSON()
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Releases []struct {
			Release string `json:"release"`
			Images  []struct {
				Devices []string `json:"devices"`
				File    string   `json:"file"`
				Name    string   `json:"name"`
				Size    int      `json:"size"`
				MD5     string   `json:"md5"`
			} `json:"images"`
		} `json:"releases"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	if len(catalog.Releases) != 1 || len(catalog.Releases[0].Images) != 1 {
		t.Fatalf("unexpected catalog: %s", raw)
	}
	img := catalog.Releases[0].Images[0]
	if img.File != firmwareName || img.Size != wantFirmwareSize {
		t.Errorf("catalog image = %+v", img)
	}
	joined := strings.Join(img.Devices, ",")
	if !strings.Contains(joined, "ascent-f401") {
		t.Errorf("catalog devices = %v", img.Devices)
	}
}

func TestHandler(t *testing.T) {
	h, err := handler()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		code int
	}{
		{"/", http.StatusOK},
		{"/index.html", http.StatusOK},
		{"/app.js", http.StatusOK},
		{"/devices/ascent-f401.js", http.StatusOK},
		{"/stages/cx10-bootstrap.js", http.StatusOK},
		{"/assets/ascent-f401-updater/v1/manifest.json", http.StatusOK},
		{"/firmware/catalog.json", http.StatusOK},
		{"/firmware/" + firmwareName, http.StatusOK},
		{"/test-firmware/", http.StatusNotFound},
		{"/no-such-file.js", http.StatusNotFound},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.code {
			t.Errorf("GET %s = %d, want %d", tc.path, rec.Code, tc.code)
		}
	}
}
