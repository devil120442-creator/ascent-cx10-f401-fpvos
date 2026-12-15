# lou-base r65：bw_auto 自動升頻（候選版，未實機確認）

使用者 2026-12-15 18:28 決定「直接照 fpvOS 改」。

## 原因

選單 Max Bandwidth=40 只是上限（runtime 送 SET 22 抬眼鏡 radio
上限、通知天空端 CAM_MAX_BW cap），不會主動升寬。lou config
`bw_auto.enable=false`，所以停在 20MHz、碼率約 26Mbps 上限。
40MHz bench 工具手動寫 gear 5 已實測升寬成功（bw=40 MHz、
link 34.51 Mbps、MCS10），證明雙端硬體/韌體能跑 40MHz，缺的
只是自動升寬驅動。

## 解法（直接照 fpvOS 上游 VRX Pro）

上游 `br-external/package/open8030/gnd-config.py` 對 VRX Pro /
SteadyDigital 把 `baseband.basic.dev.mcs.slot.bw_auto.enable`
設為 `true`，range low 5 / high 20 不變（靠 SET 22 cap 抬到
40 才升得上去），radio 依 SNR 自動升降寬，天空端跟隨協商。

CX10 Open8030 模式由 S43/S44 載入
`lib/firmware/open8030.json`，r65 只改這一處：
`bw_auto.enable: false -> true`。原廠模式的
`bb_config_gnd.json`、kernel、DTB、runtime 全部不變（單一
變數；r65 與 r64 rootfs 557 個 entry 只差 open8030.json
六個 byte，已逐檔比對）。

注意：上游 gnd-config.py 同時換 MCS 表，r65 沒有跟換——
CX10 現有 MCS 表是 lou/原廠回收值，先只開 bw_auto 驗證，
避免兩個變數一起變、失敗難判讀。

## 檔案

- `cx10-install-lou-base-r65.exe`（中文，自用）SHA-256 `7d8d0ba4f93d87e1b2d8663a14ab63de692dcc5a7b82f0f9b9b5bf3e73cf08d5`
- `cx10-install-lou-base-r65-en.exe`（English version）SHA-256 `6e6090664ada7606cefacd246f6cb7a96d154520cd3dd0c7ec5460f5f6fd0384`
- `fpvos-cx10-lou-base-r65.fwu` 21,629,375 bytes SHA-256 `2ed8bf0ef9dfa4244de5ff4fe41ec5d9203aa3c9f8b92b60d0aa770e695ffe32`
- 打包 `analysis/lou-base/make-lou-base-r65.py`、建置 `upstream-integration/cx10-install-lou-base-pc-src/build-r65.sh`

go vet 中英 + test PASS。

## 判讀

1. 刷 r65，雙端 Open8030（原廠天空端無 40 路徑，停 20 正常）。
2. 選單 Max Bandwidth=40（不能 AUTO，AUTO 不送 SET 22）、
   Max Bitrate 手動 25–40（AUTO 上限 20Mbps）。
3. 合法頻道近距離強訊號：不用 bench 工具，log/HUD 應自行
   升 `bw=40 MHz`、碼率 >26；走遠/弱訊號應自行降回 20/10/5。
   切換瞬間約 0.7s 無畫面屬正常。
4. 若強訊號長時間停 20：fetch log 看 caps SET 22 行與
   `bandwidth gear` 行，判讀是 bw_auto 未驅動還是天空端未跟隨。
5. 異常（頻繁切換掉畫面、升寬後不穩）退回 r64；r64 配對
   保存不受影響。

未實機確認前，自動升頻為設計目標；40MHz 佔頻倍增、功率譜
密度降約 3dB，距離/抗干擾下降，飛行請用合法頻道與功率。
