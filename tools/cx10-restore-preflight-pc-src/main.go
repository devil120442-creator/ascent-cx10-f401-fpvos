package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var expected = []struct{ name, hash string }{
	{"cx10-restore-stock.exe", "6c75913a9984fdc80a497002f4a77ef6252f1d320a2c27b9d289bb599c8977cf"},
	{"cx10-install-lou-base-r118.exe", "102209a4b43c7e72c590e040670db164a64b3f5de8765c7c87aedec77e5cf65c"},
	{"cx10-install-lou-base-r117.exe", "b71b7862a14ae7f839606ab528ec76e7050a41ddf7c4e4c4bcf582c44467a9b8"},
	{"cx10-install-lou-base-r67.exe", "20dd5c13f91bce36073804eaf98380a49e94786e2b45585324f47420a125b3dd"},
}

func hashReader(r io.Reader) (string, error) {
	h := sha256.New()
	_, e := io.Copy(h, r)
	return hex.EncodeToString(h.Sum(nil)), e
}

// find returns (hash, location) for name as a loose file or zip member in dirs.
func find(name string, dirs []string) (string, string) {
	for _, d := range dirs {
		p := filepath.Join(d, name)
		if f, e := os.Open(p); e == nil {
			got, e2 := hashReader(f)
			f.Close()
			if e2 == nil {
				return got, p
			}
		}
	}
	for _, d := range dirs {
		zips, _ := filepath.Glob(filepath.Join(d, "*.zip"))
		for _, zp := range zips {
			r, e := zip.OpenReader(zp)
			if e != nil {
				continue
			}
			for _, m := range r.File {
				if strings.EqualFold(filepath.Base(m.Name), name) {
					rc, e := m.Open()
					if e != nil {
						continue
					}
					got, e2 := hashReader(rc)
					rc.Close()
					if e2 == nil {
						r.Close()
						return got, zp + " 內的 " + m.Name
					}
				}
			}
			r.Close()
		}
	}
	return "", ""
}

func main() {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	logName := fmt.Sprintf("cx10-restore-preflight-%s.log", time.Now().Format("20060102-150405"))
	logPath := filepath.Join(dir, logName)
	out, e := os.Create(logPath)
	if e != nil {
		logPath = logName
		out, _ = os.Create(logPath)
	}
	if out != nil {
		defer out.Close()
	}
	w := func(s string) {
		fmt.Println(s)
		if out != nil {
			fmt.Fprintln(out, s)
		}
	}
	w("CX10 回原廠唯讀 Preflight（一鍵版，不刷機、不寫入裝置）")
	w("時間: " + time.Now().Format(time.RFC3339))
	dirs := []string{dir, filepath.Join(os.Getenv("USERPROFILE"), "Desktop", "DUMP", "FPVOS"), "."}
	w("搜尋位置: 本工具同資料夾、Desktop\\DUMP\\FPVOS、目前資料夾（散裝 exe 或 zip 內都可以，不用解壓）")
	ok := true
	for _, exp := range expected {
		got, where := find(exp.name, dirs)
		switch {
		case got == "":
			w("[FAIL] 找不到 " + exp.name + "（散裝或 zip 內都沒有）")
			ok = false
		case got == exp.hash:
			w("[OK] " + exp.name + " hash 符合：" + where)
		default:
			w("[FAIL] " + exp.name + " hash 不符：" + where + " got=" + got)
			ok = false
		}
	}
	conn, e := net.DialTimeout("tcp", "192.168.3.1:22", 3*time.Second)
	if e != nil {
		w("[WARN] 眼鏡 192.168.3.1:22 未連通（USB 未接/網路未就緒時正常，刷機前需確認）")
	} else {
		conn.Close()
		w("[OK] 眼鏡 SSH port 可達（僅連通檢查，未登入未寫入）")
	}
	w("人工確認清單（全部打勾才可刷）:")
	for _, s := range []string{
		"眼鏡電量充足並接穩定外接供電，刷機中不拔電/不拔線",
		"目前 r118 FPV/HUD/選單正常，版本已記錄",
		"配對/設定已記錄（回原廠可能需重新配對）",
		"天空端版本已記錄（原廠眼鏡配原廠天空端，fpvOS 天空端連不上是預期）",
		"SD 卡錄影已備份，log 資料夾可寫",
		"不使用 lou 原始 modified flasher，不用原廠 updater 刷非原廠映像",
	} {
		w(" [ ] " + s)
	}
	if ok {
		w("結果: 檔案檢查通過（restore/r118/r117/r67 全符合），可進入人工確認；本工具未執行刷機")
	} else {
		w("結果: 檔案檢查未通過，禁止刷機，先補齊/換正確檔案再重跑")
	}
	w("log: " + logPath)
	fmt.Println("按 Enter 結束")
	fmt.Scanln()
}
