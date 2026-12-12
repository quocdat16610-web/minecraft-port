#!/usr/bin/env bash
# Build APK Crossplay Host (v2: điều khiển từ xa + chạy server trên điện thoại) không cần Android SDK.
# Cần: JDK 17+, Go 1.24+, Python 3 + Pillow, mạng tới Maven Central (lần đầu).
set -euo pipefail
cd "$(dirname "$0")"
T=tools; C=${CACHE:-$HOME/.cache/crossplay-android}; mkdir -p "$C"
M=https://repo1.maven.org/maven2
get(){ [ -f "$C/$2" ] || curl -sSf --retry 6 --retry-delay 15 --retry-all-errors -o "$C/$2.part" "$M/$1/$2" && { [ -f "$C/$2" ] || mv "$C/$2.part" "$C/$2"; }; }
# android-all (Robolectric) = framework Android 9 đầy đủ, chỉ dùng để biên dịch
get org/robolectric/android-all/9-robolectric-4913185-2 android-all-9-robolectric-4913185-2.jar
get com/jakewharton/android/repackaged/dalvik-dx/16.0.1 dalvik-dx-16.0.1.jar
get com/android/tools/build/apksig/2.3.0 apksig-2.3.0.jar

rm -rf build && mkdir -p build/classes build/signer
javac --release 8 -nowarn -encoding UTF-8 -cp "$C/android-all-9-robolectric-4913185-2.jar" -d build/classes $(find src -name '*.java')
java -cp "$C/dalvik-dx-16.0.1.jar" com.android.dx.command.Main --dex --output=build/classes.dex build/classes
python3 $T/make_icon.py build/ic_launcher.png
# Lõi Go cho chế độ chạy server trên điện thoại (android/arm64, không cần NDK)
CORE=build/crossplay-core-arm64
(cd ../core && CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "../android/$CORE" ./cmd/crossplay)
python3 $T/mkapk.py build/classes.dex build/ic_launcher.png build/unsigned.apk "$CORE"

KS=${KEYSTORE:-crossplay-release.p12}
# Mật khẩu khoá ký: biến KEYSTORE_PASS (CI dùng secret) hoặc file android/keystore.pass (không commit)
if [ -z "${KEYSTORE_PASS:-}" ] && [ -f keystore.pass ]; then KEYSTORE_PASS=$(tr -d '\r\n' < keystore.pass); fi
PW=${KEYSTORE_PASS:-crossplay}
if [ ! -f "$KS" ]; then
  keytool -genkeypair -storetype PKCS12 -keystore "$KS" -storepass "$PW" -alias crossplay \
    -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=Crossplay Host, O=Crossplay Host, C=VN"
fi
javac -nowarn -cp "$C/apksig-2.3.0.jar" -d build/signer $T/SignApk.java
mkdir -p ../dist
java --add-exports java.base/sun.security.x509=ALL-UNNAMED --add-exports java.base/sun.security.pkcs=ALL-UNNAMED --add-exports java.base/sun.security.util=ALL-UNNAMED -cp "build/signer:$C/apksig-2.3.0.jar" SignApk "$KS" "$PW" build/unsigned.apk ../dist/CrossplayHost.apk
