# Crossplay Host – Android (v1: điều khiển từ xa)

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

## Giới hạn v1
- Chỉ dùng trong cùng Wi-Fi với PC (cổng 25600 không được mở ra Internet).
- Kết nối HTTP không mã hoá, được bảo vệ bằng mã PIN.
- Chưa có thông báo khi có người vào server (cần service chạy nền, để bản sau).
- Chạy server ngay trên điện thoại: xem `docs/ANDROID-FEASIBILITY.md` (bản v2/v3).
