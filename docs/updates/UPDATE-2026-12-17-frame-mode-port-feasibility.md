# 幀模式（分條／完整幀）移植 CX10 評估（2026-12-17）

## 先更正：不是跳幀解碼

上游 fpvOS 的 DISPLAY > 幀模式（Frame Mode）沒有「跳幀」選項，三種是：

- **分條（kFrameSplit）**：每個 slice 到達就解碼，畫面上半部先上屏、下半部後上，延遲最低，可能中間撕裂。
- **完整幀（kFrameWhole）**：slice 到達就開始解碼，但整張畫面解完才上屏，無撕裂，上游預設。
- **完整解碼（kFrameWholeDecode）**：整張畫面到齊才送解碼器，延遲最高、最保守。**CX10 現在就是這個**，選單灰色顯示「完整解碼」是實情，不是被鎖住的假象。

## CX10 為什麼灰色不能選

兩個地方同時決定：

1. UI 層：AR9311 路徑（`ui/model.cpp`）把 frame_mode 硬編碼成唯讀「完整解碼」，不產生可選控制項。可選版本在 `hud/osd_menu_rows.cpp`，那是 Rockchip/HDMI 路徑的選單。
2. 解碼層：分條與完整幀都依賴「串流解碼」——解碼器在第一個 slice 到達就開工、後續 slice 逐個 append。`radio/video_out.cpp` 只在 `vdec_->stream_supported()` 為真時才這樣餵。目前只有 Rockchip 的 `VdecRK`（配合 fpvOS 的 rockchip-mpp stream patch，`MPP_DEC_SET_STREAM_APPEND`／`MPP_DEC_GET_STREAM_TOP`）回報支援。CX10 用的是 Wave5 的 `VdecV4l2`（stateful V4L2，完整 AU 佇列），`stream_supported()` 是基底類別預設的 false。

所以只解鎖選單沒有任何效果：選了分條／完整幀，餵幀路徑仍是完整 AU，畫面行為不變，只是標籤騙人。不做這種假解鎖。

## 移植完整幀（串流解碼、整張上屏）

需要 Wave5 驅動支援「partial AU 先開工、後續 slice append、解完才輸出」。V4L2 stateful decoder API 沒有標準的 append 語意，OUTPUT buffer 就是一個 AU；要做得改 kernel wave5 驅動（自訂 control 或 buffer 旗標）加 runtime 的 `stream_start/stream_append/stream_end` 實作。CX10 日用是 lou-base（lou 的 kernel 二進位），kernel 改動無法套用到 lou kernel；自建 kernel 仍有顏色異常未解（own-build garble）。收益方面：天空端第二半 slice 約晚半個幀間隔到達，串流解碼讓解碼器在最後 slice 到達後約 1 ms 完成，而不是整張解碼時間；實際省多少取決於 Wave5 解一張 864p 的時間，未量測，估計 1–3 ms 量級。

- 成功可能性：**20–35%**（卡在 kernel，且與 lou-base 路線衝突）
- 建議：不做。若日後 own-build kernel 顏色問題解決、CX10 改跑 fpvOS kernel，再重新評估；先量 Wave5 整張解碼耗時確認收益值得。

## 移植分條（上半部先上屏）

在完整幀的全部需求之上，還需要：解碼器「上半部解完」通知（Rockchip 靠 `MPP_DEC_GET_STREAM_TOP`）、第二個 video plane、halves renderer（`display/renderer.cpp` 的 halves 路徑與 deadline commit）。CX10 的 `Ar9311Screen` 只有 primary（影片）+ overlay（UI）兩個 plane，沒有第二影片 plane，也沒有 halves 呈現邏輯。

更關鍵的是收益為負：上游 renderer 明文寫道，halves 只在螢幕明顯快於影片時才值得；100 fps 影片配 60 Hz 螢幕時 halves 比整張慢 **+8 到 +16 ms**。CX10 面板固定 60 Hz，影片 60/100/120 fps，沒有一種是螢幕明顯更快。864p60 剛好等速、864p120 是影片兩倍速，分條只會排隊更久。

- 成功可能性：**<15%**，且預期延遲變差
- 建議：不做。CX10 的低延遲方向是 864p60 配 60 Hz 面板整數比、LEAD 相位對齊，不是分條。

## 若指的是字面跳幀（丟幀降負載）

那不是上游功能。解碼前直接丟 AU 會斷 P 幀參考鏈，畫面破損到下一個 IDR／intra refresh 恢復，不可取。唯一安全的是丟 temporal layer 高層幀（tid>=1/2，參考鏈不依賴它們），前提是天空端串流有 temporal 分層——未驗證。眼鏡端解碼器目前也不是已知瓶頸（120 fps 解碼正常、卡頓研判在呈現相位與 HUD 重繪），丟層收益不明。

- 成功可能性：40–60%（若串流有 temporal 分層）
- 建議：先不做；若要驗，先抓串流看 temporal_id 分布。

## 結論

幀模式在 CX10 灰色是正確反映硬體路徑，不是少接一條線。完整幀移植卡 kernel 且收益約 1–3 ms 未量測；分條在 60 Hz 面板預期更慢。兩者都不建議投入。未實機驗證項目：Wave5 整張解碼耗時、天空端 temporal_id 分布。

---

# Frame Mode (Split / Whole) port to CX10: feasibility (2026-12-17)

## Correction first: there is no frame-skipping mode

Upstream fpvOS DISPLAY > Frame Mode has three options, none of them frame skipping:

- **Split (kFrameSplit)**: each slice decodes as it lands; the top half goes up first, the lower part after. Lowest latency, may tear in the middle.
- **Whole (kFrameWhole)**: slices decode as they land, only whole pictures go up. No tearing; upstream default.
- **Whole Decode (kFrameWholeDecode)**: whole pictures to the decoder, whole pictures up. Highest latency, most conservative. **This is what the CX10 does now**; the greyed-out menu row is accurate, not a locked feature.

## Why the CX10 row is greyed out

Two layers decide it:

1. UI: the AR9311 path (`ui/model.cpp`) hardcodes frame_mode as a read-only "Whole Decode" row. The selectable version lives in `hud/osd_menu_rows.cpp`, the Rockchip/HDMI menu path.
2. Decoder: Split and Whole both need streamed decode — the decoder starts on the first slice and later slices are appended. `radio/video_out.cpp` only feeds that way when `vdec_->stream_supported()` is true. Only Rockchip's `VdecRK` (with fpvOS's rockchip-mpp stream patch, `MPP_DEC_SET_STREAM_APPEND` / `MPP_DEC_GET_STREAM_TOP`) reports support. The CX10 uses Wave5 `VdecV4l2` (stateful V4L2, complete-AU queue), whose `stream_supported()` is the base-class false.

Unlocking the menu alone would do nothing: feeding stays whole-AU and only the label would lie. Not doing a fake unlock.

## Porting Whole (streamed decode, whole presentation)

Needs the Wave5 driver to start on a partial AU, accept appended slices, and output only when complete. The V4L2 stateful decoder API has no standard append semantics — an OUTPUT buffer is one AU — so this means kernel wave5 driver work (custom control or buffer flags) plus runtime `stream_start/stream_append/stream_end`. The CX10 daily build is lou-base (lou's kernel binary); kernel changes cannot apply to it, and the own-build kernel still has the unresolved colour garble. Benefit: the air unit's second half arrives about half a frame interval after the first, so streamed decode finishes ~1 ms after the last slice instead of a whole decode later; the actual saving depends on Wave5's 864p decode time, unmeasured, estimated 1-3 ms.

- Success estimate: **20-35%** (blocked on kernel, conflicts with the lou-base route)
- Recommendation: skip. Revisit only if the own-build kernel colour issue is solved and the CX10 runs the fpvOS kernel; measure Wave5 whole-picture decode time first.

## Porting Split (top half up early)

Everything Whole needs, plus: a decoder "top decoded" notification (Rockchip's `MPP_DEC_GET_STREAM_TOP`), a second video plane, and the halves renderer (`display/renderer.cpp` halves path with deadline commit). The CX10's `Ar9311Screen` has only primary (video) + overlay (UI) planes and no halves presentation logic.

Decisively, the benefit is negative: upstream's renderer states halves only pay off on a screen clearly faster than the video; 100 fps video on a 60 Hz screen is **+8 to +16 ms slower** in halves than whole. The CX10 panel is fixed 60 Hz with 60/100/120 fps video — never clearly faster. 864p60 is exactly equal, 864p120 is video at twice the panel rate; halves would only queue longer.

- Success estimate: **<15%**, with expected worse latency
- Recommendation: skip. The CX10 low-latency direction is 864p60 at an integer ratio to the 60 Hz panel plus LEAD phase alignment, not Split.

## If literal frame dropping was meant

That is not an upstream feature. Dropping AUs before decode breaks the P-frame reference chain and corrupts the picture until the next IDR/intra refresh. The only safe variant is shedding high temporal-layer frames (tid>=1/2), which requires the air-unit stream to have temporal layering — unverified. The goggles decoder is also not a known bottleneck (120 fps decodes fine; stutter is assessed as presentation phase and HUD redraw), so the benefit is unclear.

- Success estimate: 40-60% (if the stream has temporal layers)
- Recommendation: not now; first capture the stream and check the temporal_id distribution.

## Conclusion

The greyed-out Frame Mode on the CX10 accurately reflects the hardware path; it is not a missing wire. Whole is kernel-blocked for an unmeasured ~1-3 ms; Split is expected slower on a 60 Hz panel. Neither is worth the investment. Unverified: Wave5 whole-picture decode time, air-unit temporal_id distribution.
