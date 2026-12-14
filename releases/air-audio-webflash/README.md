# Ascent Lite+ 含音頻完整映像（Web/官方 Flasher 刷入）

候選版，未實機確認。fpvOS beta1 映像整合音頻版 kestrel-air
（cmd43 啟用、G.726LE 24kbps、fmt3；眼鏡 r58 解碼錄影）。
僅 Lite+（board 472，有麥克風）音頻有效；Lite 無麥克風。

## 選哪個
- 原廠 18.21.17 → Ascent_H_Sky_18_21_17.img
- 原廠 18.21.18 → Ascent_H_Sky_18_21_18.img
- 已是 fpvOS 也可刷對應檔名版（版本檢查以檔名/header 為準）
檔名不可改。

## 刷法
1. 天線裝好、電池供電，刷機線接 PC，關閉佔用 COM 的程式。
2. 官方 Caddx Flasher：選 Ascent Lite+ profile → CHOOSE A LOCAL FILE → 選對應 .img。
   或 fpvOS WebFlasher（https://gehee.github.io/fpvOS_flasher/）：Connect → 拖入 .img → Flash。
3. 刷機中勿斷電勿拔線，等完成重開。
4. 眼鏡切 Open8030 確認畫面；DVR「錄音」ON 錄 30 秒說話確認聲音。

## 驗證（host）
- ASW header board 3、版本 18.21.17/18，payload CRC32 重算正確，總大小 16,954,273 bytes 與原映像相同。
- boot/env/kernel/rootfs section 與 fpvOS beta1 基底逐 byte 相同；只有 fpv（usrdata）section 重建，內含 kestrel-air 124,972 bytes、mode 755、SHA-256 6f3eb89d…a630（與實機確認聲音正確的音頻 binary 相同），round-trip 提取一致。
- 無 RSA 簽章欄位被破壞：ASW 只有 CRC32（已重算）；先前版本 byte 改法實機可刷，本映像同結構。
- 17 版 SHA-256 647636de10d8dc0afe3fa0a31c5f505f9df65a224b5b59404d251f7a9d6994a1
- 18 版 SHA-256 569e4070ce256f8930ffb24bac59b84c03477dede5ddea9ecda1f075c723bee5

## 風險/退回
- 未實機確認：先 bench 測試勿裝機飛；刷錯版本檔名會被拒（status -6）不寫入。
- 退回：fpvOS Flasher Switch to stock firmware，或重刷原廠映像；只停用音頻用 rollback 工具部署原版 kestrel-air。
