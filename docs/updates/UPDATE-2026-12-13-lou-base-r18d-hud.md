# lou-base r18d HUD（2026-12-13）

眼鏡電壓精校：r18c 顯示 7.84~7.89V（中值 7.865V）、實測 8.102V，
ratio 14771 × 8.102 / 7.865 ≈ **15216 permille**（預設值；
若裝置有 `/persist/fpvos/cx10-vin-ratio` 覆蓋檔需刪或改 15216）。

其餘與 r18c 相同：GPS 時速/高度、ARMED/DISARMED、未連天空端顯示電壓、
無反烏龜標示；kernel/DTB 不變。

- fwu `fpvos-cx10-lou-base-r18d-hud.fwu` 21,428,730 bytes，SHA-256 `e15ae8bb…850a`
- 中文 exe SHA-256 `8b84a583…7c14`；English version `7a5eadac…9bd8`
- 打包 `analysis/lou-base/make-lou-base-r18d-hud.py`，exe 建置 `build-r18d-hud.sh`
- go vet 中/英、go test PASS；r16b 回復未動

驗證：刷後不連天空端左下應約 8.10V。異常刷回 r16b。
