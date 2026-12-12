# UPDATE lou-base r4（2026-12-12）：S62 等 i2c 節點後重啟 kestrel 修按鍵

## 判讀前提

- r3 畫面正常、按鍵無反應。key-diag v2（`user/files/cx10-key-diag-20261212-221959.log`）：
  runtime 為 dev 版（hash 相符）、gnd401 有分派，但
  `panel: ADC=unavailable LINK=n/a beeper=ready`。
- 無任何程序占用 `/dev/i2c-1`（fuser/fd 掃描皆空）；硬體後來讀取正常
  （按住 OK raw=0x0690、1354mV、key="ok"），供電/reg/讀法/電壓表全對。
- r3 boot log：S45 panel `WARN /dev/i2c-4 not present`——rcS 期間 i2c
  adapter 的 devtmpfs 節點尚不存在（i2c-dev 與 DesignWare 皆 builtin，
  屬 deferred probe 晚註冊），開機後某時才出現。
- panel 在 kestrel 啟動（S60）只 open `/dev/i2c-1` 一次、失敗不重試，
  故整段 session 按鍵死亡。S45 的 LCD bias 0x14 寫入同樣錯過
  （畫面仍正常，bias 保留/預設值）。

## r4 變更（單一變因）

rootfs 新增 `etc/init.d/S62cx10-panel-fix`（755），其餘與 r3 相同
（kernel/DTB byte-identical）：

- 背景等待 `/dev/i2c-1` 與 `/dev/i2c-4` 出現（上限 60 秒，console 印耗時）
- 補寫 LCD bias reg 0x00/0x01 = 0x14（已是 0x14 則只記錄）
- 若 kestrel current.log 有 `panel: ADC=unavailable`，重啟 S60 一次，
  並印重啟後 panel 行

## 交付

- `analysis/lou-base/fpvos-cx10-lou-base-r4.fwu`：21,317,959 bytes，
  SHA-256 `e985687315b32a1a0e949faf77b3caf56bf419a8cd82e26de5d6d0c59ba5dd7d`，
  board_id 401，header/CRC/payload hash/limits 驗證通過
- `upstream-integration/cx10-install-lou-base.exe`（標題 lou-base r4）：
  SHA-256 `08e38639703204bf89487152e7197a0815ca8e2ff1e8dbb10d09f0a5dfb22752`，
  無確認流程、單一 log、go vet/test PASS
- 打包腳本 `analysis/lou-base/make-lou-base-r4.py` 可重現；
  S62 已 round-trip 解包驗證 mode 755 + sh 語法 OK

## 驗證清單

雙擊 exe 直接刷（自動 reboot + 錄 log，單一檔案），等背光亮 10–20 秒：

- 顏色正常、方向正確
- boot log 有 `cx10-panel-fix:` 行（節點出現耗時、bias 狀態、
  重啟後 panel 行應為 `ADC=ready`）
- 按鍵逐一：上/下/左/右/OK/ESC/REC/MATCH
- radio arlink0、圖傳有影像
- 異常刷 `cx10-install-lou.exe` 回 lou 全版；log 傳回判讀
