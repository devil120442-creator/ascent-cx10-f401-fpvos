#!/bin/sh
# cx10-probe.sh — CX10 (F401) 實機唯讀探測程式
#
# 在原廠 18.21.17 正常開機、畫面亮著的狀態下，於 shell 執行：
#     sh cx10-probe.sh
# 可選參數：log 檔路徑（預設 /tmp/cx10-probe.log），例如存到 SD 卡：
#     sh cx10-probe.sh /usrdata/record/cx10-probe.log
#
# 全部唯讀：不寫 NAND、不改 GPIO 方向或值、不刷機。
# 唯一寫入 sysfs 的動作是 export gpio20/gpio68（若尚未 export），
# 那只是建立 sysfs 節點以便讀值，不改方向或值。
#
# 目標（見 hardware-verify.md）：
#   1. GM8827C 的 I2C bus 與位址（讀 reg 0x0000 應回 0x4401）
#   2. GM8827C PDWN 是 GPIO20 還是 GPIO68
#   3. GPIO65 是 MPU6509 CS 還是 ADV7280_INT
#   附帶抓 cmdline / mtd / meminfo / ps 供後續 GPT 與 backend 核對。
#
# 跑完把輸出（或 log 檔）整段貼回即可。

LOG="${1:-/tmp/cx10-probe.log}"

# ---------- 小工具 ----------

section() {
    echo ""
    echo "=================================================="
    echo "== $1"
    echo "=================================================="
}

have() {
    command -v "$1" >/dev/null 2>&1
}

# 有 timeout 指令就用它包住可能卡住的探測（單次 3 秒）
run_to() {
    if have timeout; then
        timeout 3 "$@"
    else
        "$@"
    fi
}

# ---------- 主程式 ----------

main() {

echo "CX10 實機唯讀探測 — $(date 2>/dev/null)"
echo "uname: $(uname -a 2>/dev/null)"
if [ -r /etc/app.version ]; then
    echo "--- /etc/app.version ---"
    cat /etc/app.version
fi

# 找原廠 camera 工具
CAMERA=""
for p in /usrdata/bin/camera /usr/bin/camera; do
    if [ -x "$p" ]; then CAMERA="$p"; break; fi
done
if [ -z "$CAMERA" ] && have camera; then
    CAMERA=$(command -v camera)
fi
if [ -z "$CAMERA" ]; then
    CAMERA=$(find /usrdata -name camera -type f 2>/dev/null | head -n 1)
fi
echo "camera 工具: ${CAMERA:-（找不到）}"
if have i2cdetect; then
    echo "i2cdetect: $(command -v i2cdetect)"
else
    echo "i2cdetect: （找不到，GM8827C 掃描將跳過）"
fi

# ---------- 0. 對照測試：按鍵 ADC（已知裝置，驗證 camera 用法） ----------

section "0. 對照測試：前面板按鍵 ADC (i2c-1, 0x54)"
echo "已知：reg 0 讀 2 bytes，mV = ((raw>>4)&0xff)*12.9；"
echo "無按鍵時電壓應接近 0，按住某鍵時落在該鍵電壓 ±89mV。"
if [ -n "$CAMERA" ]; then
    echo "\$ $CAMERA -r 1 0x54 0x00 1 2"
    run_to "$CAMERA" -r 1 0x54 0x00 1 2
    echo "(exit=$?)"
else
    echo "無 camera 工具，跳過。"
fi

# ---------- 1. GM8827C I2C bus / 位址 ----------

section "1. GM8827C I2C bus 與位址（reg 0x0000 應回 0x4401）"

FOUND_BUS=""
FOUND_ADDR=""
SWAP_BUS=""
SWAP_ADDR=""

if [ -z "$CAMERA" ]; then
    echo "無 camera 工具，無法探測。請手動找 usr_data0/bin/camera 的位置。"
elif ! have i2cdetect; then
    echo "無 i2cdetect，不做盲掃（避免對未知裝置送 2-byte 位址讀取）。"
    echo "請手動用 camera 對候選位址讀 reg 0x0000，找回 0x4401 的組合。"
else
    # bus 1 最可能（HAL open 設定第一個 word 是 1），先試；無再試其他
    for bus in 1 0 2 3 4; do
        if [ -n "$FOUND_BUS" ]; then break; fi
        if [ ! -e "/dev/i2c-$bus" ]; then
            echo "--- bus $bus: /dev/i2c-$bus 不存在，跳過 ---"
            continue
        fi
        echo "--- bus $bus: i2cdetect -y -r $bus ---"
        DETECT=$(run_to i2cdetect -y -r "$bus" 2>&1)
        echo "$DETECT"
        case "$DETECT" in
            *UU*)
                echo "（注意：UU = 已被 kernel driver 佔用；GM8827C 在原廠是"
                echo "  userspace HAL 存取，預期顯示為一般位址而非 UU。）"
                ;;
        esac
        # 取出回應的位址（兩位 hex），逐一用 camera 確認
        ADDRS=$(echo "$DETECT" | awk 'NR>1 { for (i=2;i<=NF;i++) if ($i ~ /^[0-9a-f][0-9a-f]$/) print $i }')
        if [ -z "$ADDRS" ]; then
            echo "bus $bus 無回應位址。"
            continue
        fi
        for addr in $ADDRS; do
            # 已知鄰居跳過，避免干擾
            if [ "$bus" = "1" ] && [ "$addr" = "54" ]; then
                echo "bus 1 位址 0x54：已知按鍵 ADC，跳過。"
                continue
            fi
            if [ "$bus" = "4" ] && [ "$addr" = "3e" ]; then
                echo "bus 4 位址 0x3e：已知 LCD 偏壓 IC，跳過。"
                continue
            fi
            echo "\$ $CAMERA -r $bus 0x$addr 0x0000 2 2"
            OUT=$(run_to "$CAMERA" -r "$bus" "0x$addr" 0x0000 2 2 2>&1)
            RC=$?
            echo "$OUT"
            echo "(exit=$RC)"
            case "$OUT" in
                *4401*|*"44 01"*)
                    FOUND_BUS="$bus"
                    FOUND_ADDR="$addr"
                    echo ">>> 找到：bus $bus，位址 0x$addr，reg 0x0000 回 0x4401"
                    break
                    ;;
                *0144*|*"01 44"*)
                    SWAP_BUS="$bus"
                    SWAP_ADDR="$addr"
                    echo ">>> 注意：bus $bus 位址 0x$addr 回傳含 0144，可能是"
                    echo "    byte 順序相反的 0x4401，請人工確認原始輸出。"
                    ;;
            esac
        done
    done
    if [ -z "$FOUND_BUS" ]; then
        echo "未找到回 0x4401 的組合（已掃 bus 1/0/2/3/4 的回應位址，"
        echo "跳過已知 0x54/0x3e）。請把上面的完整輸出貼回分析。"
        if [ -n "$SWAP_BUS" ]; then
            echo "byte-swap 候選：bus $SWAP_BUS，位址 0x$SWAP_ADDR（回 0144）。"
        fi
    fi
fi

# ---------- 2. PDWN：GPIO20 vs GPIO68 ----------

section "2. GM8827C PDWN：GPIO20 vs GPIO68（顯示亮著時讀）"
echo "run.sh 說 GPIO20，clean 腳本說 GPIO68；亮著時為 1 的較可能是 PDWN。"

read_gpio() {
    n="$1"
    if [ ! -e "/sys/class/gpio/gpio$n/value" ]; then
        ( echo "$n" > /sys/class/gpio/export ) 2>/dev/null
    fi
    v=$(cat "/sys/class/gpio/gpio$n/value" 2>/dev/null)
    d=$(cat "/sys/class/gpio/gpio$n/direction" 2>/dev/null)
    echo "gpio$n: value=${v:-?} direction=${d:-?}"
    # 回傳值給摘要用
    eval "GPIO${n}_VAL=\"\${v:-?}\""
}
GPIO20_VAL="?"
GPIO68_VAL="?"
read_gpio 20
read_gpio 68

echo "--- /sys/kernel/debug/gpio（相關行）---"
if [ -r /sys/kernel/debug/gpio ]; then
    grep -i -E "gpio-(20|68|65) |pdwn|adv7280|mpu" /sys/kernel/debug/gpio \
        || echo "（無相符行）"
else
    echo "debugfs 不可用（未掛載或無權限）。"
fi

# ---------- 3. GPIO65：MPU6509 CS vs ADV7280_INT ----------

section "3. GPIO65：MPU6509 CS vs ADV7280_INT"

echo "--- dmesg | grep -i -E 'mpu|invensense|6509|adv7280' ---"
DMESG_OUT=$(dmesg 2>/dev/null | grep -i -E "mpu|invensense|6509|adv7280")
if [ -n "$DMESG_OUT" ]; then
    echo "$DMESG_OUT"
else
    echo "（無相符行；可能是 ring buffer 已捲掉開機訊息，"
    echo "  此時以功能面判斷為主：頭追是否正常、AV-in 是否有作用。）"
fi

echo "--- ls /sys/bus/spi/devices/ ---"
ls /sys/bus/spi/devices/ 2>/dev/null || echo "（無法讀取）"
for d in /sys/bus/spi/devices/*/; do
    [ -d "$d" ] || continue
    name=$(cat "${d}modalias" 2>/dev/null)
    echo "$d modalias=${name:-?}"
done

echo "--- /proc/interrupts（相關行）---"
grep -i -E "mpu|adv7280" /proc/interrupts 2>/dev/null \
    || echo "（無相符行）"

# ---------- 4. 附帶抓取 ----------

section "4. 附帶抓取（GPT / backend / DRAM 核對用）"

echo "--- /proc/cmdline ---"
cat /proc/cmdline 2>/dev/null
echo ""
echo "--- /proc/mtd ---"
cat /proc/mtd 2>/dev/null || echo "（無 /proc/mtd）"
echo "--- /proc/meminfo（前 3 行）---"
head -n 3 /proc/meminfo 2>/dev/null
echo "--- dmesg | grep -i -E 'memory|nand|mtd'（前 20 行）---"
dmesg 2>/dev/null | grep -i -E "memory|nand|mtd" | head -n 20
echo "--- ps ---"
ps 2>/dev/null || ps aux 2>/dev/null || echo "（ps 不可用）"

# ---------- 摘要 ----------

section "摘要（貼回這段＋上面完整輸出）"
if [ -n "$FOUND_BUS" ]; then
    echo "GM8827C I2C：bus = $FOUND_BUS ，位址 = 0x$FOUND_ADDR （讀 reg 0x0000 = 0x4401）"
elif [ -n "$SWAP_BUS" ]; then
    echo "GM8827C I2C：未確認；byte-swap 候選 bus = $SWAP_BUS ，位址 = 0x$SWAP_ADDR （回 0144，待人工確認）"
else
    echo "GM8827C I2C：未找到（見第 1 節完整輸出）"
fi
echo "PDWN：顯示亮時 gpio20 = $GPIO20_VAL ，gpio68 = $GPIO68_VAL"
echo "GPIO65：見第 3 節 dmesg / spi / interrupts 輸出"
echo "頭追功能：正常 / 異常（請人工填）；AV-in：有作用 / 無作用（請人工填）"
echo ""
echo "探測結束。log 存於：$LOG"

}

# 同時輸出到終端與 log 檔（tee 不存在時只輸出終端）
if have tee; then
    main 2>&1 | tee "$LOG"
else
    main 2>&1
    echo "（無 tee，未存 log；請直接複製終端輸出。）"
fi
