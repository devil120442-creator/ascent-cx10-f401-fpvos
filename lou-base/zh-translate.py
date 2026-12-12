#!/usr/bin/env python3
import pathlib, re
ROOT = pathlib.Path.home()/"workspace/.fpvos-build/output/kestrel-runtime/work-zh/kestrel-gnd"
T = {
"GROUND UNIT":"地面端","AIR UNIT":"天空端","VIDEO":"影像","RADIO":"無線電","DISPLAY":"顯示","SYSTEM":"系統","INFO":"資訊","SERIAL":"串列",
"ADVANCED":"進階","CANOPY":"面板","CAPABILITIES":"能力","FLIGHT CONTROLLER":"飛控","IDLE SCREEN":"待機畫面","WHERE YOU FLY":"飛行地區",
"VRX Radio Firmware":"眼鏡無線電韌體","Radio Firmware":"無線電韌體","Radio Driver":"無線電驅動","Analog Receiver":"類比接收",
"Auto Standby":"自動待機","Auto Record":"解鎖自動錄影","Standby Mode":"待機模式","Bind":"配對","Channel":"頻道","Country":"國家","Area":"地區",
"Amateur Licence":"業餘無線電執照","TX Power":"發射功率","TX Power Mode":"功率模式","Max Bandwidth":"最大頻寬","Max Bitrate":"最大位元率",
"Max MCS":"最大 MCS","Link Profile":"鏈路模式","Link Edge Warning":"鏈路邊緣警告","Auto":"自動","Stock":"原廠",
"Video Mode":"影像模式","Camera":"相機","Max Exposure":"最大曝光","Anti-Flicker":"防閃爍","White Balance":"白平衡","Brightness":"亮度",
"Contrast":"對比","Saturation":"飽和度","Sharpness":"銳利度","Rotate":"旋轉","Picture Size":"畫面大小","Frame Mode":"幀模式","Frames":"幀",
"Strips":"分條","Decoder":"解碼器","Background Video":"背景影像","Focus Mode":"對焦模式","Refresh Sync":"刷新同步","Sync Margin":"同步餘量",
"Screen Mode":"螢幕模式","UI Scaling":"介面縮放","HUD Style":"HUD 樣式","Dynamic HUD":"動態 HUD","Betaflight OSD":"Betaflight OSD",
"Debug Info":"除錯資訊","FPS Counter":"FPS 計數","Theme":"主題","Scene":"場景","Clock":"時鐘","Timezone":"時區","WiFi AP":"WiFi 熱點",
"Source":"來源","Record OSD":"錄製 OSD","Folder":"資料夾","Space Left":"剩餘空間","Format DVR":"格式化錄影區","Format SD Card":"格式化 SD 卡",
"Gallery":"相簿","Recording":"錄影","Recordings":"錄影檔","RECORDINGS":"錄影檔","PLAYBACK":"播放","DELETE":"刪除","CANCEL":"取消",
"Delete this recording?":"刪除此錄影？","No recordings in this folder":"此資料夾無錄影檔","EXPORT WITH HUD":"匯出含 HUD",
"Model":"型號","Version":"版本","HW Version":"硬體版本","SW Version":"軟體版本","Kernel":"核心","Build":"建置","Data":"資料",
"Capabilities":"能力","Canopy Voltage":"面板電壓","Battery Cells":"電池節數","Battery Type":"電池類型","Voltage Offset":"電壓偏移",
"Trick Library":"技巧庫","Trick Score":"技巧分數","PER CELL":"每節","PACK":"整包","NONE":"無","NOTHING":"無","FULL":"完整",
"SMALL":"小","MEDIUM":"中","EXTREME":"極致","FIXED":"固定","STATIC":"靜態","LAST PICTURE":"最後畫面","NOT ON THIS UNIT":"此機不支援",
"NOT SUPPORTED":"不支援","UNAVAILABLE":"不可用","NO AIR UNIT FOUND":"找不到天空端","NO SIGNAL":"無訊號","No Signal":"無訊號",
"ENTER: BIND":"OK：配對","ENTER: CANCEL":"OK：取消","ENTER: ERASE ALL":"OK：全部清除","ENTER: FORMAT":"OK：格式化",
"ENTER: OPEN":"OK：開啟","ENTER: RETRY":"OK：重試","ENTER: START":"OK：開始","PRESS AGAIN":"再按一次","FORMATTING":"格式化中",
"ALREADY LINKED":"已連線","RECEIVING VIDEO":"接收影像中","Receiving":"接收中","Ready":"就緒","PAUSED":"暫停","SEEKING":"搜尋中",
"NO PREVIEW":"無預覽","ASSETS MISSING":"資源缺失","ARENA FULL":"記憶體已滿","ARENA":"記憶體","AUTO HOP":"自動跳頻",
"Enter applies it, no restart.":"按 OK 套用，不需重開機。","Start recording when armed, stop when disarmed. Enter applies.":"解鎖開始錄影、上鎖停止。按 OK 套用。",
"Browse and play recordings.":"瀏覽與播放錄影檔。","Where recordings are written.":"錄影檔寫入位置。","Room remaining on the recordings partition.":"錄影分區剩餘空間。",
"What REC captures: the FPV stream, or the screen.":"REC 錄製內容：圖傳串流或整個畫面。","Start or stop recording; the REC button does the same.":"開始或停止錄影；REC 鍵相同。",
"Pairs this VRX with an air unit.":"將眼鏡與天空端配對。","The air unit's low-power standby.":"天空端低功率待機。",
"Changes the air unit's camera.":"變更天空端相機設定。","Panel backlight. Lifts video and HUD together.":"面板背光，影像與 HUD 一起提升。",
"Size of HUD type and menu contents. The menu panel stays put.":"HUD 與選單字體大小，選單面板不變。",
"Which overlay is drawn over the video.":"影像上繪製的覆蓋層。","Which hues carry which meaning.":"各色相代表的意義。",
"Let the panels move with the aircraft.":"讓面板隨飛機移動。","Draw Betaflight's own OSD across the screen.":"在畫面繪製 Betaflight OSD。",
"Where you fly, starting with the part of the world.":"飛行地區，先選世界區域。","The country you fly in: its rules for the radio's channels.":"飛行國家：無線電頻道規則。",
"Whether you hold an amateur radio licence.":"是否持有業餘無線電執照。","Which local time the clock and recording filenames use.":"時鐘與錄影檔名使用的當地時間。",
"When the time is shown at the top of the screen, and how it is written.":"畫面頂部顯示時間的時機與格式。",
"Radio output. More reaches further and runs hotter.":"無線電輸出，越大傳越遠、越熱。",
"This VRX's own radio firmware. The air unit's is not changed.":"眼鏡自身的無線電韌體，不變更天空端。",
"Turns this VRX into an analog 5.8 GHz receiver (AnalogAscention). Back ":"將眼鏡變成類比 5.8GHz 接收機。返回",
"ARROWS  Select     OK  Choose     BACK / REC  Close":"方向鍵 選擇     OK 確認     BACK/REC 關閉",
"LEFT / RIGHT  Choose     OK  Confirm     BACK  Cancel":"左右 選擇     OK 確認     BACK 取消",
"BACK  Cancel export":"BACK 取消匯出","Press bind again to cancel":"再按配對取消",
"Keep this mode? Enter keeps it, Back goes back - by itself in %d s.":"保留此模式？OK 保留，BACK 返回，%d 秒後自動返回。",
"Delete this recording?":"刪除此錄影？","Video, thumbnail and recorded HUD data will be removed.":"影像、縮圖與錄製 HUD 資料將被移除。",
"Recorded HUD unavailable":"錄製 HUD 不可用","Showing ":"顯示中 ","Pending: ":"待套用：",
}
files=["hud/lvgl/model.cpp","hud/lvgl/view.cpp","hud/osd_menu_rows.cpp","hud/hud_menu.cpp"]
chars=set()
for f in files:
    p=ROOT/f; s=p.read_text(); n=0
    for en,zh in sorted(T.items(),key=lambda kv:-len(kv[0])):
        old='"'+en+'"'; new='"'+zh+'"'
        c=s.count(old)
        if c: s=s.replace(old,new); n+=c; chars.update(zh)
    p.write_text(s); print(f,n)
# collect all CJK chars present in translated files
allc=set()
for f in files:
    allc.update(ch for ch in (ROOT/f).read_text() if ord(ch)>=0x2E80)
(ROOT/"tools/zh_chars.txt").write_text("".join(sorted(allc)),encoding="utf-8")
print("cjk chars",len(allc), "".join(sorted(allc)))
