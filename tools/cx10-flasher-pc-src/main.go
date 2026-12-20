// cx10-flasher：一鍵啟動 CX10 本地 flasher（Windows 單檔 exe）。
//
// 內嵌 flasher-cx10 網頁檔案與 board-401 .fwu 韌體，啟動後在
// 127.0.0.1 提供 HTTP 服務並自動開啟瀏覽器。只做啟動包裝，
// 不改 flasher 的刷入邏輯與安全閘門；Web Serial 需要 Chrome/Edge。
package main

import (
	"crypto/md5"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"runtime"
	"strings"
)

//go:embed all:web
var webFS embed.FS

//go:embed firmware
var firmwareFS embed.FS

const firmwareName = "fpvos-cx10-lou-base-r118.fwu"
const firmwareRelease = "lou-base-r118 (CX10 board 401, stock 18.21.17 -> fpvOS)"

func firmwareBytes() ([]byte, error) {
	return firmwareFS.ReadFile("firmware/" + firmwareName)
}

// catalogJSON 產生 flasher 頁面讀取的 firmware/catalog.json，
// 讓內嵌韌體直接出現在頁面的韌體選單（devices 對應 CX10 兩個 profile）。
func catalogJSON() ([]byte, error) {
	b, err := firmwareBytes()
	if err != nil {
		return nil, err
	}
	md5sum := md5.Sum(b)
	catalog := map[string]any{
		"releases": []any{
			map[string]any{
				"release": firmwareRelease,
				"images": []any{
					map[string]any{
						"devices": []string{"ascent-f401", "fpvos-ascent-f401"},
						"file":    firmwareName,
						"name":    firmwareName,
						"size":    len(b),
						"md5":     hex.EncodeToString(md5sum[:]),
					},
				},
			},
		},
	}
	return json.Marshal(catalog)
}

func handler() (http.Handler, error) {
	web, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}
	catalog, err := catalogJSON()
	if err != nil {
		return nil, err
	}
	fw, err := firmwareBytes()
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/firmware/catalog.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(catalog)
	})
	mux.HandleFunc("/firmware/"+firmwareName, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+firmwareName+"\"")
		_, _ = w.Write(fw)
	})
	fileServer := http.FileServer(http.FS(web))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// 目錄請求一律回 index.html（flasher 是單頁應用）；
		// test-firmware/ 不存在時回 404，讓頁面知道這不是 build 電腦。
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p == "test-firmware" || strings.HasPrefix(p, "test-firmware/") {
			http.NotFound(w, r)
			return
		}
		if p == "" || p == "." || p == "index.html" {
			// 直接回 index.html，避免 FileServer 對 index.html 的 301 轉址。
			b, err := fs.ReadFile(web, "index.html")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(b)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	})
	return mux, nil
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

func listen(preferred int) (net.Listener, int, error) {
	for _, port := range []int{preferred, 0} {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return ln, ln.Addr().(*net.TCPAddr).Port, nil
		}
		if port == 0 {
			return nil, 0, err
		}
		fmt.Printf("埠 %d 被占用，改用自動分配的埠。\n", preferred)
	}
	return nil, 0, fmt.Errorf("unreachable")
}

func main() {
	portFlag := flag.Int("port", 8000, "本機 HTTP 埠（被占用時自動換埠）")
	noBrowser := flag.Bool("no-browser", false, "不要自動開啟瀏覽器")
	flag.Parse()

	fw, err := firmwareBytes()
	if err != nil {
		fmt.Println("內嵌韌體讀取失敗：", err)
		pause()
		os.Exit(1)
	}
	sha := sha256.Sum256(fw)

	h, err := handler()
	if err != nil {
		fmt.Println("初始化失敗：", err)
		pause()
		os.Exit(1)
	}
	ln, port, err := listen(*portFlag)
	if err != nil {
		fmt.Println("啟動本機伺服器失敗：", err)
		pause()
		os.Exit(1)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/", port)

	fmt.Println("==================================================")
	fmt.Println(" CX10 原廠刷回 r118 Flasher（一鍵啟動版）")
	fmt.Println("==================================================")
	fmt.Printf(" Flasher 網址：%s\n", url)
	fmt.Printf(" 內嵌韌體：%s\n", firmwareName)
	fmt.Printf(" 韌體大小：%d bytes\n", len(fw))
	fmt.Printf(" 韌體 SHA-256：%s\n", hex.EncodeToString(sha[:]))
	fmt.Println()
	fmt.Println(" 使用步驟：")
	fmt.Println("  1. CX10 正常開機、穩定外接供電，USB 連接電腦，")
	fmt.Println("     拔除其他 Ascent 裝置。")
	fmt.Println("  2. 瀏覽器必須用 Chrome 或 Edge（Web Serial 需求），")
	fmt.Println("     其他瀏覽器無法連接裝置。")
	fmt.Println("  3. 頁面按 Connect，選 1d6e:0101 裝置。")
	fmt.Println("  4. 先確認顯示 Caddx Ascent HD Goggles CX10 (F401)")
	fmt.Println("     與 stock 18.21.17；身份/版本不符不要刷，")
	fmt.Println("     把頁面 log 全文截圖回報。")
	fmt.Println("  5. 韌體已內嵌，會出現在頁面韌體選單；也可從")
	fmt.Printf("     %sfirmware/%s 下載。\n", url, firmwareName)
	fmt.Println()
	fmt.Println(" 安全警告：")
	fmt.Println("  - backend 為 GPT 已修版（4f234e94…），2026-12-20")
	fmt.Println("    已實機回原廠成功；但原廠->r118 bootstrap 安裝")
	fmt.Println("    尚未實機跑過，仍有變磚風險，勿斷電/拔線。")
	fmt.Println("  - 刷入中會重開機並要求再選 RAM updater 埠")
	fmt.Println("    （1d6b:0104）；選錯/身份不符會自動中止。")
	fmt.Println("  - 身份不符時 flasher 會中止，不要繞過檢查。")
	fmt.Println()
	fmt.Println(" 關閉方式：關閉此視窗，或按 Ctrl+C。")
	fmt.Println("==================================================")

	if !*noBrowser {
		if err := openBrowser(url); err != nil {
			fmt.Println("自動開啟瀏覽器失敗，請手動用 Chrome/Edge 開啟：", url)
		}
	}
	if err := http.Serve(ln, h); err != nil {
		fmt.Println("伺服器結束：", err)
		pause()
	}
}

func pause() {
	if runtime.GOOS == "windows" {
		fmt.Print("按 Enter 關閉視窗...")
		var s string
		_, _ = fmt.Scanln(&s)
	}
}
