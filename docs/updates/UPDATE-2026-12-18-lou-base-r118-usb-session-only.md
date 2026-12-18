# lou-base r118：USB直播/PC螢幕/USB相簿開機預設關候選（2026-12-18）

使用者要求三功能每次開機都預設關（session-only）。

現況查證（r117 原始碼）：USB相簿本來就 session-only（r91，
app 啟動重置）；但 USB直播 與 PC螢幕 會把 ON 寫入持久設定
（settings.set + flush），開機以持久值初始化服務，保留上次
ON；開機互鎖只在兩者同時 ON 時關 PC螢幕。

改了什麼、為什麼（r118，r117 基底，只換 runtime；kernel/
DTB/MAC/相簿 daemon/身分 PID 0115 不變）：app 啟動、服務讀
設定之前，三項一律強制 OFF 並 flush 清除持久殘留值（舊版
殘留或異常斷電留下的 ON 也清）。選單顯示 OFF、不開 socket、
面板維持 FPV、USB gadget 維持 NCM+ACM 網路。選單手動開仍
可用，互鎖與 r117 rollback 修復保留。

檔案：zip `cx10-r118-usb-session-only.zip`（23,655,142
bytes，SHA-256
`92615bd9cf5f6209625834262b7f07dae4f0068cc91012d88498126029925535`，
含 r118 中文安裝器 + readme）。安裝器 SHA-256
`102209a4b43c7e72c590e040670db164a64b3f5de8765c7c87aedec77e5cf65c`，
English
`79fd21fed6035b58937962c8a97e0b9bbd8cc6c019d86d182a3c4e064c4d29b2`。
`.fwu` 21,623,955 bytes，SHA-256
`11d9e75a1d929d33d2bd30148aae0f33f84af85392f22b795996abc359831b36`，
分區餘裕 133,997。runtime SHA-256
`8eaf9aa94595260dd476da4bf9e1ed2d5ce40e8b4d8eb383e46f7bc4696b4d4b`。
DUMP 寫入未完成：配對 PC 當下 offline，
zip 在 workspace 待 PC 上線後補放
`C:\Users\user\Desktop\DUMP\FPVOS` 並驗證落地。

驗證：runtime 交叉建置成功、二進位含 session-only 字串；
打包斷言（r117 基底 hash/MAC/相簿身分/CRC/分區上限）通過；
安裝器 go vet/test 中英 PASS。未實機：三項重開機 OFF、
手動開仍可用、互鎖不回歸。

測試步驟：刷 r118 確認三項 OFF/FPV/USB網路正常；分別開
直播、PC螢幕、相簿確認可用後不關直接重開機，三項應全
OFF 且再手動開仍可用；快速切換只有一項 ON。異常退 r117。

盲點：每次要用都要先在眼鏡手動開（Pad 串流 app 先開
PC螢幕再推流）；app 重啟（非整機重開）也會清 OFF；相簿
ON 時 app 異常重啟的 gadget 恢復沿用既有行為，未實機。

交代 Dot 檢查：啟動清 OFF 時機是否在所有服務/選單讀值
之前、flush 失敗時行為、舊 persist 殘留清除、互鎖與
r117 閘門不回歸、未實機不宣稱已修好。

---

# lou-base r118: USB live / PC screen / USB gallery default OFF at boot candidate (2026-12-18) [English version]

User asked for all three to default OFF at every boot
(session-only). Verified r117 behaviour: gallery already reset
at app start (r91), but USB live and PC screen persisted ON
across reboot (settings.set + flush, services initialised from
the persisted value; the boot interlock only dropped PC screen
when both were ON).

What changed and why (r118, r117 base, runtime only; kernel/
DTB/MAC/gallery daemon/identity PID 0115 unchanged): at app
start, before services read the settings, all three are forced
OFF and flushed, clearing any persisted ON from an older build
or abnormal power loss. Menu shows OFF, no listener starts,
panel stays FPV, gadget stays NCM+ACM. Manual turn-ON and the
interlock / r117 rollback fix are kept.

Files: `cx10-r118-usb-session-only.zip` (23,655,142 bytes,
SHA-256 as above; Chinese installer + readme). DUMP delivery
pending: the paired PC was offline, zip is in the workspace
until the PC is back. Verification: runtime cross-build,
binary string check, packaging assertions, installer go
vet/test zh+en PASS. Not on hardware yet. Test: flash r118,
confirm all OFF/FPV/USB network; turn each ON, reboot without
turning it off, confirm all OFF and manual ON still works;
fast switching keeps one ON. Fall back r117. [English version]
