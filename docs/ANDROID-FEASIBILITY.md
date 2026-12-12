# Báo cáo khả thi: Crossplay Host trên Android

*12/2026. Mức độ chắc chắn: ✅ đã kiểm tra thực tế · 📖 đọc từ mã nguồn/tài liệu chính thức · ⚠ suy luận, cần thử trên máy thật.*

## Kết luận nhanh

| Phương án | Khả thi | Rủi ro | Công sức | Khuyến nghị |
|---|---|---|---|---|
| **A. Điều khiển từ xa** server đang chạy trên PC (bật/tắt, log, whitelist, gửi địa chỉ) | ✅ Cao | Thấp | ~1–2 ngày | **Làm trước** |
| **B. Chạy server ngay trên điện thoại** (Paper + Geyser + Floodgate, chế độ LAN) | ⚠ Được, nhưng chỉ hợp máy mạnh | Trung bình–cao | ~1–2 tuần | Làm sau, gắn nhãn "thử nghiệm" |
| B + **playit trên điện thoại** | ❌ Không dùng thẳng được bản chính thức | Cao | +3–5 ngày (tự build) | Chỉ làm nếu B ổn |

Đề xuất: **phát hành APK có chế độ A trước.** Chế độ B làm trong cùng app như một tuỳ chọn "Chạy server trên máy này (thử nghiệm)", với điều kiện máy có ≥ 6 GB RAM.

---

## 1. Lõi Go chạy trên Android — ✅ khả thi
- ✅ Đã build `core` cho Android: `GOOS=android GOARCH=arm64 CGO_ENABLED=0` ra file `ELF aarch64, PIE, interpreter /system/bin/linker64` (~8 MB). Không cần sửa code.
- 📖 Android 10+ (targetSdk ≥ 29) cấm `exec()` file nằm trong thư mục ghi được của app (W^X). Cách giải là đặt file trong APK ở `jniLibs/arm64-v8a/libcore.so`, khai báo `android:extractNativeLibs="true"` (AGP: `useLegacyPackaging = true`), rồi chạy từ `applicationInfo.nativeLibraryDir`. Thư mục này không ghi được nên được phép exec.
- Giao diện: WebView nạp chính giao diện web hiện có (`http://127.0.0.1:25599`). Không phải viết UI riêng.

## 2. Java 25 trên Android ARM64 — ⚠ khả thi, đã có người làm, nhưng phải tự build và đóng gói
- 📖 Minecraft 26.x (Paper 26.3) **cần Java 25** (API PaperMC: `java.version.minimum = 25`), nên không dùng được JRE 21.
- 📖 Có bản OpenJDK build riêng cho Android (dùng bionic của NDK, không dùng glibc):
  - `PojavLauncherTeam/android-openjdk-build-multiarch`: có JRE 8/17/21, **chưa có 25**.
  - `FCL-Team/Android-OpenJDK-Build`: có nhánh **`Build_JRE_25`**. Launcher **Amethyst-Android** (kế thừa PojavLauncher, cập nhật 11/2026) khai báo `InternalRuntime.JRE_25 → components/jre-25` và lấy file `jre25-multiarch` từ CI của dự án này.
  - Các bản này phát hành dưới dạng **artifact của GitHub Actions**: cần đăng nhập mới tải được và artifact có hạn sử dụng. Muốn dùng ổn định thì phải **fork, tự build, rồi đăng lên GitHub Releases của dự án mình**. Giấy phép GPLv2 + Classpath Exception cho phép phân phối lại, kèm mã nguồn.
- 📖 Nạp JVM vượt W^X: Amethyst (targetSdk 34) giải nén JRE vào thư mục dữ liệu của app rồi **`dlopen` `libjli.so`, `libjvm.so`… ngay trong tiến trình** (JNI `JNI_CreateJavaVM`) thay vì exec file `java`. Việc này chạy được trên Android hiện tại vì W^X chỉ cấm exec, không cấm dlopen. Cho server, có hai cách:
  1. Một tiến trình riêng (`android:process=":server"`) gọi `JNI_CreateJavaVM` chạy `paper.jar`. Khi Paper `System.exit()`, chỉ tiến trình đó tắt.
  2. Đóng gói một launcher nhỏ `libjavalauncher.so` trong `jniLibs` (exec được), launcher này dlopen JVM trong thư mục dữ liệu. Cách này giữ nguyên mô hình "lõi Go chạy tiến trình con" như trên Windows. **Khuyến nghị cách 2.**
- ⚠ Dung lượng: JRE 25 arm64 khoảng 45–70 MB. Nên **tải lần đầu** (giống bản Windows) thay vì nhét vào APK.
- ⚠ Chưa chạy thử Paper 26.3 trên JRE Android: môi trường build ở đây không có máy ảo Android.

## 3. Chạy nền không bị hệ điều hành giết — ✅ có cách chuẩn
- 📖 **Foreground Service** có thông báo thường trực. Android 14+ bắt buộc khai báo loại service: dùng `foregroundServiceType="specialUse"`. Loại `dataSync` bị giới hạn 6 giờ/ngày trên Android 15 nên không dùng.
- 📖 `PARTIAL_WAKE_LOCK` + `WifiManager.WifiLock` (`WIFI_MODE_FULL_HIGH_PERF`) + xin `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS`.
- ⚠ Một số hãng (Xiaomi/MIUI, Oppo/ColorOS, Vivo, Samsung "Ứng dụng ngủ") vẫn giết app chạy nền mạnh tay. Cần màn hình hướng dẫn tắt tối ưu pin theo từng hãng.
- 📖 Quyền `POST_NOTIFICATIONS` (Android 13+) để thông báo thường trực hiển thị.

## 4. playit.gg trên Android — ❌ bản chính thức không dùng thẳng được
- ✅ Đã tải `playit-linux-aarch64` (v2.1.0): `ELF aarch64, statically linked`, build cho **`aarch64-unknown-linux-musl`**. Phân giải tên miền qua `getaddrinfo` của musl, mà musl đọc **`/etc/resolv.conf`**. Android không có file này.
- ⚠ Khi đó musl mặc định hỏi DNS tại `127.0.0.1:53`, không có gì trả lời → agent không kết nối được `api.playit.gg`. App Android cũng không mở được cổng 53 để làm DNS giả (cổng < 1024 cần root).
- Cách khả thi: **tự build playit-agent (mã nguồn mở) cho `aarch64-linux-android`** bằng Rust + Android NDK trên GitHub Actions. Khi đó nó dùng `getaddrinfo` của bionic nên DNS chạy bình thường. Mã nguồn đã có sẵn nền tảng `android` trong danh sách. Công sức khoảng 3–5 ngày kể cả CI.
- Cách thay thế không cần playit trên điện thoại: chế độ **mở port** (UPnP) vẫn dùng được. Nhưng điện thoại thường dùng 4G (CGNAT) hoặc Wi-Fi nhà, nên chỉ hữu ích khi dùng Wi-Fi nhà có UPnP.

## 5. Phát gói LAN (multicast) trên Android — ✅ đơn giản
- 📖 Cần `WifiManager.MulticastLock` + quyền `CHANGE_WIFI_MULTICAST_STATE`. Lõi Go gửi multicast tới 224.0.2.60:4445 như trên Windows. Lock do phần Java của app giữ, trong lúc service chạy.
- ⚠ Điểm phát Wi-Fi (hotspot) của chính điện thoại: Bedrock/Java trên máy khác vào qua IP hotspot (thường `192.168.43.1` hoặc `10.x`) được, nhưng multicast trên hotspot tuỳ hãng.

## 6. RAM và hiệu năng — ⚠ giới hạn thực tế lớn nhất
- Paper 26.3 + Geyser + Floodgate + ViaVersion: heap tối thiểu khoảng **1–1.5 GB**. Cả tiến trình JVM chiếm khoảng 1.6–2.2 GB RAM thật.
- Mặc định: `-Xmx1G` với máy < 6 GB RAM (kèm cảnh báo "máy yếu"), `-Xmx1536M` với máy ≥ 6 GB. Đặt `view-distance=4–5`, `simulation-distance=4`, tối đa 4–5 người chơi.
- ⚠ CPU điện thoại sinh chunk chậm (khám phá vùng mới dễ lag), máy nóng và tốn pin. **Cắm sạc khi làm host.**
- ⚠ **Vừa làm host vừa chơi Minecraft PE trên cùng điện thoại:** về kỹ thuật được (Bedrock vào `127.0.0.1:19132`), nhưng Minecraft PE tốn 1.5–3 GB RAM nên máy dưới 8 GB dễ bị giết một trong hai. Nên chỉ khuyến nghị cho máy 8 GB trở lên.
- Geyser cần Internet khi bật server (như trên Windows).

## 7. Phương án A — điều khiển từ xa: ✅ gần như đã có sẵn
- Bản Windows đã có API điều khiển từ xa: cổng 25600, mã PIN 6 số, khoá 1 phút sau 5 lần sai, ẩn PIN và nút tường lửa khi truy cập từ xa.
- APK chỉ cần:
  - Màn hình nhập địa chỉ + PIN, hoặc quét QR mà PC hiển thị.
  - Tự tìm PC trong mạng: thêm một bộ trả lời UDP broadcast vào lõi, giống MC Bridge trước đây.
  - WebView mở giao diện, cho phép HTTP trong LAN (`usesCleartextTraffic`).
  - Thêm nút "Thêm vào Minecraft" dùng `minecraft://?addExternalServer=Tên|ip:port`.
- Build được ngay trong môi trường hiện tại bằng chuỗi công cụ không cần Android SDK đã dùng cho MC Bridge (javac + dx + apksig từ Maven Central). Cách này không phụ thuộc phần nào rủi ro ở trên.

## 8. Lựa chọn `targetSdk` (đánh đổi quan trọng)
| | targetSdk 28 (như MC Bridge) | targetSdk 34+ |
|---|---|---|
| Exec file tải về (java, playit) | Được (W^X chưa áp dụng) | Phải dùng `jniLibs` / dlopen |
| Foreground service | Không cần khai báo loại | Bắt buộc `specialUse` |
| Cài ngoài (sideload) | Được, Android 14+ hiện cảnh báo "ứng dụng cũ" | Bình thường |
| Lên Google Play | Không | Được |
| Rủi ro tương lai | Android có thể nâng mức targetSdk tối thiểu được cài | Thấp |

Khuyến nghị: **targetSdk 34 + jniLibs** cho bền. Bản đầu (phương án A) có thể dùng 28 cho nhanh, vì A không cần exec gì.

## 9. Giới hạn của môi trường build hiện tại
- Không có Android SDK/NDK: `dl.google.com` bị chặn. Không có máy ảo Android.
- Phương án A build được ở đây.
- Phương án B cần NDK để build launcher JNI và (nếu muốn) playit cho Android. Hướng làm: **GitHub Actions**, nên cần repo GitHub. Mọi thử nghiệm trên điện thoại thật do bạn thực hiện theo checklist mình sẽ viết.

## 10. Kế hoạch đề xuất
1. **APK v1 – điều khiển từ xa (A):**
   - Tìm PC tự động, đăng nhập bằng PIN/QR, WebView giao diện.
   - Thông báo khi có người vào (tuỳ chọn).
   - Nút "Thêm vào Minecraft".
2. **APK v2 – host trên điện thoại, chế độ LAN (B):**
   - Fork và build JRE 25 Android (nhánh `Build_JRE_25`) lên Releases.
   - `libjavalauncher.so` + `libcore.so` trong `jniLibs`.
   - Foreground Service + WakeLock + WifiLock + MulticastLock.
   - Mặc định RAM/view-distance thấp, cảnh báo máy yếu.
3. **APK v3 – khác mạng trên điện thoại:**
   - Build playit cho `aarch64-linux-android` bằng CI.
   - Tái dùng luồng claim + đọc tunnel đã có trong lõi.

Bạn duyệt kế hoạch thì mình bắt đầu làm APK v1 ngay. APK v1 build được hoàn toàn trong môi trường này.
