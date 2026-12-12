# Crossplay Host – Android (v2)

Màn hình chính có 2 lựa chọn:
1. **🖥 Điều khiển server trên máy tính** (từ v1).
2. **📱 Chạy server trên điện thoại này** (v2, thử nghiệm). Chỉ dùng cho cùng Wi-Fi.

## Chạy server trên điện thoại (v2)
- Lõi Go (`android/arm64`, `CGO_ENABLED=0`) nằm trong `assets/core/crossplay-core-arm64`. App chép lõi ra `files/bin/` rồi chạy.
  - Lõi để ở assets thay vì `lib/` để APK vẫn cài được trên máy 32-bit cho chế độ điều khiển.
  - targetSdk 28 cho phép chạy file trong thư mục của app (luật W^X chỉ áp dụng từ targetSdk 29).
- `HostService` là Foreground Service có thông báo thường trực và nút "Tắt server". Service giữ `PARTIAL_WAKE_LOCK`, `WifiLock` (HIGH_PERF) và `MulticastLock`, đồng thời xin quyền bỏ tối ưu pin.
- Lõi tự tải **Java 25 cho Android** từ Release `jre25-android` của repo. File này được workflow `.github/workflows/jre-android.yml` build từ `FCL-Team/Android-OpenJDK-Build`, nhánh `Build_JRE_25`, ghim commit.
  - Java chạy bằng `bin/java`, với `LD_LIBRARY_PATH=lib/server:lib`, `-Djava.io.tmpdir`, `HOME`, `TMPDIR`.
- DNS: Android không có `/etc/resolv.conf`, nên app truyền DNS của mạng hiện tại qua biến `CROSSPLAY_DNS`. Lõi dùng các DNS đó, nếu không được thì dùng 8.8.8.8 / 1.1.1.1.
- Mặc định cho điện thoại:
  - RAM 1 GB (máy dưới 6 GB) hoặc 1,5 GB.
  - view-distance 5, tối đa 5 người chơi.
  - Chặn máy dưới 3,5 GB RAM, cảnh báo máy dưới 6 GB. Chỉ hỗ trợ ARM64.
- playit.gg chưa có trên điện thoại (xem ANDROID-FEASIBILITY §4). Chế độ Mở port vẫn dùng được.
- Nếu app bị tắt, server cũng tắt theo (`Pdeathsig`). Tắt bằng nút trong app hoặc trong thông báo thì world được lưu trước.

## Điều khiển server trên máy tính (v1)
App điều khiển server Crossplay Host **đang chạy trên máy tính** trong cùng Wi-Fi:
- Tự tìm máy tính bằng UDP broadcast `CROSSPLAY_DISCOVER` (cổng 25601). Nếu router chặn broadcast thì quét từng địa chỉ trong mạng /24.
- Mở bảng điều khiển `http://IP:25600` trong WebView. Đăng nhập bằng mã PIN 6 số, cookie được lưu 30 ngày.
- Giao diện trên điện thoại giống hệt trên PC: bật/tắt server, log, chế độ mạng, whitelist/OP/kick, sao lưu (tải về thư mục Download), khôi phục bằng file zip.
- Nút **➕ Thêm vào Minecraft** dùng `minecraft://?addExternalServer=Tên|host:port`. Nút **⇄ Đổi máy** để chọn máy tính khác.
- Từ xa **không** đổi được mã PIN, không tắt được điều khiển từ xa, không mở được tường lửa. Mã PIN bị ẩn.

## Build (không cần Android SDK)
```bash
android/build.sh
```
- Biên dịch bằng `javac` với `android-all` (framework Android 9, Robolectric, lấy từ Maven Central) làm classpath. Chuyển sang dex bằng `dx`.
- `tools/mkapk.py` tự mã hoá `AndroidManifest.xml` nhị phân và `resources.arsc` (chỉ chứa icon).
- Ký APK chuẩn v2 bằng `apksig`.
- minSdk 24 (Android 7), targetSdk 28. Phiên bản v1 không cần exec file nào. `usesCleartextTraffic=true` vì bảng điều khiển là HTTP trong mạng LAN.
- Khoá ký: `android/crossplay-release.p12` (mật khẩu mặc định `crossplay`, đổi bằng biến `KEYSTORE_PASS`). **Không commit khoá này.** Giữ nó để các bản sau cài đè được.

## Giới hạn
- Chỉ dùng trong cùng Wi-Fi với PC (cổng 25600 không được mở ra Internet).
- Kết nối HTTP không mã hoá, được bảo vệ bằng mã PIN.
- Chưa có thông báo khi có người vào server (cần service chạy nền, để bản sau).
- Chạy server trên điện thoại **chưa được thử trên máy thật**. Đặc biệt chưa biết bản Java build từ FCL có chạy được Paper 26.3 khi gọi trực tiếp `bin/java` hay không. Xem TESTING.md mục H.
- Các hãng Xiaomi/Oppo/Vivo/Samsung có thể vẫn tắt server khi tắt màn hình, dù đã bỏ tối ưu pin.
