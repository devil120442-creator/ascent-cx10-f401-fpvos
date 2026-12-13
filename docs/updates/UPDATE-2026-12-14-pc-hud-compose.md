# PC HUD 合成工具（2026-12-14）

使用者要求：做 PC 合成工具（電腦端把 HUD 燒進 FPV 錄影）。

## 先查原有功能

fpvOS 上游與我們既有 PC 工具都沒有電腦端合成程式；HUD 資料錄在
錄影旁的 telemetry sidecar（`<name>.mp4.telemetry.jsonl`，
kestrel.telemetry v1），眼鏡端相簿匯出（r37–r39）是唯一既有合成路徑。
本工具在 PC 重用同一份資料與同一套 glyph atlas，不重造格式。

## 做法

- 讀 telemetry sidecar：snapshot/update 行、53x20 Betaflight OSD grid、
  `hud_v1`（hud_ipc::encode(HudData)）左右 canopy panels 字串。
- 渲染：BF OSD 用眼鏡同一 glyph atlas（1536x864 profile，28x43，
  gzip 內嵌）與同一 cell 幾何縮放；左右 panels 用同一 canopy font
  atlas 平面排版（非眼鏡透視 canopy 逐像素複刻，內容/字串相同）。
- 合成：overlay RGBA pipe 給 ffmpeg，`overlay` filter 全幀合成，
  864p120 不抽幀、解析度不降；overlay 串流上限 60 Hz（HUD 變化
  遠慢於此），ffmpeg 以 eof_action=repeat 保持。輸出 HEVC
  （libx265 crf18 veryfast，hvc1），原檔不更動，成品
  `<name>_hud.mp4` 放原位置旁。
- 批次：一鍵雙擊掃描所在資料夾（含子資料夾）所有有 telemetry 的
  錄影；也可拖檔案/資料夾到 exe 上。已存在輸出自動跳過
  （`-overwrite` 重做）。`-codec hevc_nvenc` 可用 NVIDIA 硬編加速。
- ffmpeg：先找 exe 旁/PATH，找不到時自動下載 Windows essentials 版
  （gyan.dev，ffmpeg.org 連結的 Windows build）一次並快取在 exe 旁。

## 交付

- `upstream-integration/cx10-hud-compose.exe`
  SHA-256 `84ec5a947e705515c933e8d600d018fdf446f63443349be871f813455330761f`
- `upstream-integration/cx10-hud-compose-en.exe` (English version)
  SHA-256 `9609d191745642a1deee4b689cd539236e19e40bb8bd0b7680342db17d5ac5e1`
- 原始碼 `upstream-integration/cx10-hud-compose-pc-src/`
  （assets/NOTICE.txt 記 atlas 來源與 hash）

## 驗證（host 合成測試，未實機錄影確認）

- go vet/test 中英 PASS（HUD decode、telemetry snapshot/update/截斷尾、
  渲染非空）。
- 合成測試：1536x864@120、2 秒 HEVC + 合成 telemetry → 輸出
  1536x864 HEVC、120 fps、240 幀（與原檔相同，全幀）、畫面含
  BF OSD grid、左右 panels、時鐘；批次重跑正確跳過已完成輸出。
- 本 VM（1.5 CPU）libx265 veryfast 約 6.5 倍慢於實時；一般 PC
  較快，NVIDIA 顯卡可用 `-codec hevc_nvenc` 大幅加速。

## 使用

1. 把 SD 卡錄影複製到 PC，**連同 `.mp4.telemetry.jsonl` 一起複製**
   （沒有 sidecar 就沒有 HUD 資料）。
2. 把 `cx10-hud-compose.exe` 放進錄影資料夾雙擊，或拖檔案/資料夾
   到 exe 上。
3. 成品為同資料夾 `*_hud.mp4`；原檔保留不動。

## GUI 版（2026-12-14）

`cx10-hud-compose.exe` / `cx10-hud-compose-en.exe`（English version）改為 Windows 原生視窗介面（純 Go Win32，免安裝、單檔）：

- 拖放錄影檔/資料夾進視窗，或「加入檔案/加入資料夾」多選；清單可移除選取/清空
- 雙擊開啟時自動掃描目前/ exe 所在資料夾預載清單；拖到 exe 上開啟也會預載
- 編碼器下拉（libx265 / libx264 / hevc_nvenc）、覆寫已存在成品勾選
- 開始合成後進度條（整體）+ 狀態（第幾部/百分比）+ log 區；可取消（終止 ffmpeg，成品不完整不保留）
- 合成核心不變：telemetry sidecar + glyph atlas、全幀（864p120 不抽幀）、輸出 `*_hud.mp4` 原檔不動、ffmpeg 缺失自動下載
- 主控台批次模式保留：`cx10-hud-compose.exe -cli [檔案/資料夾...]`

驗證：go vet（linux/windows × 中/英）、go test 中/英 PASS；PE subsystem=GUI。未實機（Windows）確認視窗操作。

## UI 版沒有回應修復（v2，2026-12-14 00:38 實機回報）

原因：
1. Go 主 goroutine 未鎖 OS thread，Win32 視窗屬於建立它的 thread，
   訊息迴圈可能被排程器搬到別的 thread，GetMessageW 在錯誤的
   thread queue 上永久阻塞，視窗顯示「沒有回應」。
2. 啟動預載在 UI thread 同步遞迴掃描 cwd + exe 資料夾，掃完前
   訊息迴圈還沒開始，大資料夾直接凍結；雙擊時 cwd == exe 資料夾
   還整棵樹掃兩次。
3. log channel 滿時 log() 阻塞呼叫者，UI thread 自己呼叫會死結。

解法：
- runUI 開頭 runtime.LockOSThread()。
- addPaths 改 goroutine 背景掃描，結果以 wmAppAdd 訊息回 UI
  thread 套用；掃描中按開始會提示稍候。拖放/選檔/選資料夾同樣
  非同步。
- collect() 去重掃描根目錄（cwd == exe 資料夾只掃一次），並跳過
  .git/node_modules/$RECYCLE.BIN/System Volume Information。
- log() 改非阻塞（滿了丟棄該行），buffer 256→1024。

交付（版本命名，避免下載到舊檔）：
- `upstream-integration/cx10-hud-compose-v2.exe`
  SHA-256 `91d85ea78f414d37ace5167471e56a0277da99835160de26d7bdd84917873957`
- `upstream-integration/cx10-hud-compose-en-v2.exe` (English version)
  SHA-256 `3530c384788307e1bd73e552d0eb9a10c0711461752b47de1417ff623ba8b146`
- go vet（linux/windows × 中/英）、go test 中/英 PASS；Windows
  實機待確認（開窗應立即回應，掃描在背景進行並顯示進度 log）。

## v3（2026-12-14 00:44）ffmpeg 內嵌、免下載

- 原因：v2 首次使用自動下載 gyan.dev essentials，實際約 119MB（訊息誤寫 30MB），且無進度、逾時 10 分鐘、失敗還會靜默重下載一次，看起來像卡住。
- 解法：ffmpeg 9.1 essentials 的 `ffmpeg.exe` 壓縮（39MB）內嵌進 exe，首次合成自動解壓到 `%TEMP%\cx10-hud-compose\`（只需一次，之後直接用），完全免下載、免安裝。ffprobe 非必須（probe 有 `ffmpeg -i` fallback），故未內嵌。exe 46MB。
- 保險：旁邊/PATH 已有 ffmpeg 優先用它；內嵌解壓失敗才走下載，下載有每 2 秒進度（MB/%/速度）+進度條、30 秒無資料自動中止、取消鈕可中止、只下載一次。
- 交付：`cx10-hud-compose-v3.exe` SHA-256 `2ec85f67…b911`、`cx10-hud-compose-en-v3.exe`（English version）`fc815a76…d3e4`；go vet/test 中英 PASS。未 Windows 實機確認。
- 注意：`assets/ffmpeg.exe.zip` 39MB 不應同步進 GitHub repo（binary），同步時排除。

## v4（2026-12-14 01:19 實機回報）版面對齊眼鏡 + Betaflight OSD 預設關

原因：
1. PC 版左右 panels 是自創的平面底角方框（470px 寬、逐行堆疊），
   不是眼鏡的 canopy 翼面版面，文字互相重疊、位置與眼鏡不同。
2. Betaflight OSD grid 無條件燒入；眼鏡上它是設定開關
   （model bf_osd，view.cpp `bf_osd && hud_visible && serial.fresh`），
   使用者眼鏡上沒開，所以 PC 成品多出一整層 BF OSD
   （FIREFLY/ON 計時/電壓/溫度等）與 canopy 重疊。

解法：
- canopy 版面 1:1 移植眼鏡原始碼（新增 canopy.go）：
  render/software/canopy.hpp 的 frame/project/text_quad 幾何
  （1200x620 mockup、0.26 rad 翼面 yaw、3.4° slant）、
  hud/lvgl/hud_view.cpp 的 panel 組成（wedge 地面、上下 rail、
  CELL/SAG 與 RC RSSI/VIDEO 分段軌、primary/secondary/state/
  recording/detail 列座標與字級）、perspective_text +
  projective.hpp 的 glyph strip + homography 透視扭曲、
  assetgen 的 wedge alpha mask、hud_theme 五主題色（依 hud_v1 theme）。
  時鐘對齊 view.cpp（24px、36/1080、alpha 0.9），status 對齊
  hud_view（KESTREL 48px @0.39h、status 20px @0.44h）。
- Betaflight OSD 改預設關：GUI 新增勾選「包含 Betaflight OSD
  （眼鏡上預設不顯示）」，主控台 `-bf` 才燒入。
- 回歸測試 TestRenderLayoutBFOffByDefault：BF 關時上緣零像素、
  panels 在左右下角、中央下緣無重疊；開時 BF 有畫。
  host 預覽圖目視確認翼面/斜角/分段軌與眼鏡一致、無重疊。

交付：`cx10-hud-compose-v4.exe`
SHA-256 `5fbf593448d549f4d21a89de036313944b34c646a0fff9b2bae1476083dfa8c7`、
`cx10-hud-compose-en-v4.exe`（English version）
`fe1b5e73c36e143e7a5d61c5a14bd83157724edf592dbb1d70afe11a35da856f`；
go vet（linux/windows × 中/英）、go test 中/英 PASS。
未 Windows 實機確認；舊版 v3 不要再用（版面錯誤）。
