# Crossplay Host

Bấm một nút để máy tính trở thành server **Minecraft Java (TLauncher) + Bedrock (điện thoại)** chơi chung. Không cần thuê VPS, không cần biết kỹ thuật.

- **Lõi:** Go, một file `.exe` khoảng 10 MB. Lõi chạy server Paper (TCP 25565) kèm các plugin Geyser + Floodgate (Bedrock UDP/TCP 19132, UDP 19133) và ViaVersion + ViaBackwards.
- **Mạng:**
  - Cùng Wi-Fi: phát multicast LAN.
  - **playit.gg:** tự liên kết qua link claim và tự đọc địa chỉ tunnel.
  - **Mở port:** dùng UPnP, kiểm tra port, phát hiện CGNAT.
  - Đổi chế độ khi server đang chạy mà không phải khởi động lại server.
- **Giao diện:** HTML/JS tiếng Việt nhúng trong lõi. Trên Windows giao diện mở như cửa sổ app (Edge `--app`). Trên Android dự kiến hiển thị trong WebView.
- **Tải tự động** từ API chính thức, có kiểm tra checksum:
  - PaperMC Fill v3
  - download.geysermc.org
  - Modrinth
  - Adoptium (Temurin JRE 25)
  - GitHub releases của playit-agent

Hướng dẫn cho người dùng: [docs/HUONG-DAN.md](docs/HUONG-DAN.md) · Hướng dẫn test: [docs/TESTING.md](docs/TESTING.md) · Giới hạn đã biết: [docs/KNOWN-LIMITS.md](docs/KNOWN-LIMITS.md)

## Cấu trúc
```
core/                    Go (build cho windows/amd64; dự kiến android/arm64)
  cmd/crossplay/         điểm khởi động, cổng 127.0.0.1:25599 (+ 0.0.0.0:25600 khi bật điều khiển từ xa)
  internal/setup/        tải & chọn phiên bản: Java, Paper, Geyser, Floodgate, Via*, playit
  internal/server/       tiến trình Paper, đọc log (người chơi, Geyser), cấu hình Geyser, world backup/restore
  internal/netmode/      LAN multicast, playit (claim + agent + tunnel), mở port (UPnP, ipify, mcsrvstat)
  internal/app/          điều phối + HTTP API + mã PIN
  internal/platform/     Windows: tường lửa, job object, cửa sổ Edge
  web/index.html         giao diện
docs/                    hướng dẫn, test, giới hạn
scripts/build-windows.sh đóng gói dist/CrossplayHost-Windows.zip
android/                 app Android (v1 điều khiển từ xa, v2 server trên điện thoại), build không cần SDK
.github/workflows/       build.yml (exe + apk mỗi lần push), jre-android.yml (JRE 25 Android → Release)
```

## Build
```bash
scripts/build-windows.sh
```
```bash
cd core && go test ./...
```
Chạy thử trên Linux (không mở cửa sổ):
```bash
cd core && CROSSPLAY_DATA=/tmp/cxh CROSSPLAY_NO_WINDOW=1 go run ./cmd/crossplay
```

## Quy trình Geyser
1. Lần đầu bật server, Geyser tự tạo `config.yml`.
2. Khi log có `Done (`, app chỉnh `auth-type: floodgate`, `transport: both`, `webrtc-port: 19133` và `server-name`, rồi gửi lệnh `geyser reload`. Đã kiểm tra: reload áp dụng được cả thay đổi transport, không cần khởi động lại server.
3. Từ lần bật thứ hai trở đi, config được chỉnh trước khi chạy.
4. Sau khi chạy, app gửi `geyser version` để đọc dải phiên bản Java/Bedrock và hiển thị trong giao diện.

## Trạng thái
- [x] Bước 1 – kiến trúc (Go + web UI + Floodgate)
- [x] Bước 2 – bản Windows: LAN, playit, mở port (đã test end-to-end phần server trên Linux; cần test trên Windows thật theo TESTING.md)
- [x] Bước 3 – hướng dẫn test
- [x] Bước 4a – báo cáo khả thi Android: [docs/ANDROID-FEASIBILITY.md](docs/ANDROID-FEASIBILITY.md)
- [x] Bước 4b – APK v1: điều khiển từ xa ([android/README.md](android/README.md))
- [x] APK v2: chạy server trên điện thoại (cùng mạng, thử nghiệm) + GitHub Actions build JRE 25 Android và app
- [x] Cài plugin từ Modrinth ngay trong app (tab 🧩 Plugin)
- [x] Server Fabric + mod (tab 🧱 Mod): mod cài trên server hoặc trên TLauncher, gói mod .zip, Hydraulic thử nghiệm cho điện thoại
- [x] iPhone: điều khiển qua Safari / PWA (tương thích iOS 12)
- [x] Chạy 24/7: tự khởi động lại khi sập/treo, chạy khi mở Windows, chống ngủ, sao lưu và khởi động lại theo lịch, hiện TPS
- [ ] APK v3: playit trên điện thoại (build playit cho aarch64-linux-android)
