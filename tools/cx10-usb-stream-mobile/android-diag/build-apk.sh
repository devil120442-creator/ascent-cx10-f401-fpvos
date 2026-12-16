#!/usr/bin/env bash
# Build the CX10 USB-stream Android APK without Gradle.
# Needs: JDK 17 (JAVA_HOME), Android SDK platform 34 + build-tools 34
# (ANDROID_SDK). Defaults match the local toolchain layout used to
# produce the shipped APK; override with env vars on other machines.
set -euo pipefail
cd "$(dirname "$0")"

JAVA_HOME="${JAVA_HOME:-$HOME/workspace/.tools/android/jdk17}"
ANDROID_SDK="${ANDROID_SDK:-$HOME/workspace/.tools/android/sdk}"
export PATH="$JAVA_HOME/bin:$PATH"
OUT="${1:-cx10-usb-diag-android.apk}"
BT="$ANDROID_SDK/build-tools/34.0.0"
AJAR="$ANDROID_SDK/platforms/android-34/android.jar"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

# Host test for the diagnostic verdict logic first; a broken parser must not ship.
mkdir -p "$WORK/test"
"$JAVA_HOME/bin/javac" -encoding UTF-8 -d "$WORK/test" \
  src/com/cx10/usbdiag/DiagVerdict.java test/DiagVerdictTest.java
"$JAVA_HOME/bin/java" -cp "$WORK/test" DiagVerdictTest

mkdir -p "$WORK/classes" "$WORK/dex"
"$JAVA_HOME/bin/javac" -encoding UTF-8 -source 8 -target 8 -bootclasspath "$AJAR" \
  -d "$WORK/classes" src/com/cx10/usbdiag/*.java
"$BT/d8" --lib "$AJAR" --min-api 26 --output "$WORK/dex" \
  $(find "$WORK/classes" -name '*.class')

"$BT/aapt2" link -o "$WORK/unsigned.apk" -I "$AJAR" \
  --manifest AndroidManifest.xml --min-sdk-version 26 --target-sdk-version 34
cd "$WORK/dex" && zip -q "$WORK/unsigned.apk" classes.dex && cd - >/dev/null
"$BT/zipalign" -f 4 "$WORK/unsigned.apk" "$WORK/aligned.apk"

KEYSTORE="${KEYSTORE:-$HOME/.android/debug.keystore}"
if [ ! -f "$KEYSTORE" ]; then
  mkdir -p "$(dirname "$KEYSTORE")"
  "$JAVA_HOME/bin/keytool" -genkeypair -keystore "$KEYSTORE" \
    -storepass android -keypass android -alias androiddebugkey \
    -keyalg RSA -keysize 2048 -validity 10000 \
    -dname "CN=Android Debug,O=Android,C=US" >/dev/null 2>&1
fi
"$BT/apksigner" sign --ks "$KEYSTORE" --ks-pass pass:android \
  --key-pass pass:android --out "$OUT" "$WORK/aligned.apk"
"$BT/apksigner" verify "$OUT"
echo "APK: $OUT"
sha256sum "$OUT"
