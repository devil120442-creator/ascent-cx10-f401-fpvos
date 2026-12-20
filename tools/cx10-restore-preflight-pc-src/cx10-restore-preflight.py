#!/usr/bin/env python3
import hashlib, os, socket, datetime, sys
EXPECTED={
 "cx10-restore-stock.exe":"b9b4f1e428122a6fa60f9fd36a93cd874c824f7708022cb615cf418888e274f3",
 "cx10-install-lou-base-r118.exe":"102209a4b43c7e72c590e040670db164a64b3f5de8765c7c87aedec77e5cf65c",
 "cx10-install-lou-base-r117.exe":"b71b7862a14ae7f839606ab528ec76e7050a41ddf7c4e4c4bcf582c44467a9b8"}
dirs=[os.path.dirname(os.path.abspath(__file__)), os.path.expandvars(r"%USERPROFILE%\Desktop\DUMP\FPVOS"), os.getcwd()]
log=f"cx10-restore-preflight-{datetime.datetime.now():%Y%m%d-%H%M%S}.log"; lines=[]
def w(s): print(s); lines.append(s)
w("CX10 回原廠唯讀 Preflight（不刷機、不寫入裝置）"); ok=True
for name,want in EXPECTED.items():
    found=next((os.path.join(d,name) for d in dirs if os.path.exists(os.path.join(d,name))),None)
    if not found: w(f"[FAIL] 找不到 {name}"); ok=False; continue
    h=hashlib.sha256(open(found,'rb').read()).hexdigest()
    w(f"[{'OK' if h==want else 'FAIL'}] {name} hash {'符合' if h==want else '不符 '+h} {found}"); ok=ok and h==want
w("[OK] r67 fallback 存在" if any(os.path.exists(os.path.join(d,"cx10-install-lou-base-r67.exe")) for d in dirs) else "[WARN] r67 fallback 不在同資料夾/DUMP")
try:
    socket.create_connection(("192.168.3.1",22),3).close(); w("[OK] 眼鏡 SSH port 可達（僅連通，未登入未寫入）")
except Exception as e: w(f"[WARN] 眼鏡未連通（USB/網路未就緒時正常）: {e}")
for s in ["電量充足+穩定外接供電，刷機中不拔電/線","r118 FPV/HUD/選單正常且版本已記錄","配對/設定已記錄（回原廠可能重新配對）","天空端版本已記錄（原廠眼鏡配原廠天空端）","SD 錄影已備份","不用 lou 原始 flasher，不用原廠 updater 刷非原廠映像"]:
    w(" [ ] "+s)
w("結果: "+("檔案通過，可人工確認；未刷機" if ok else "檔案未通過，禁止刷機"))
open(log,'w',encoding='utf-8').write("\n".join(lines)); print("log:",log)
