# Hướng dẫn test (1 PC host + 1 máy TLauncher + 1 điện thoại)

Chuẩn bị:
- **PC-A (host):** Windows 10/11, chạy `CrossplayHost.exe`.
- **PC-B:** có TLauncher.
- **Điện thoại:** Minecraft Bedrock, bản trong dải "Bedrock: …" mà app hiển thị.

Ghi kết quả từng bước: ✅ đạt / ❌ lỗi (chụp màn hình + tab **Log Server** và **Log Mạng**).

## A. Lần chạy đầu
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| A1 | Chạy `CrossplayHost.exe` lần đầu | Cửa sổ app mở ra (Edge dạng app), trạng thái "Đang tắt" |
| A2 | Bấm 🛡 **Mở tường lửa Windows** → Yes | Báo "Đã mở tường lửa" |
| A3 | Bấm **Mở server** | Thanh tiến trình chạy qua các bước tải Java → Paper → geyser → floodgate → viaversion → viabackwards |
| A4 | Đợi | Trạng thái "Đang chạy". Khung xanh ghi "Java: dùng bản X … Bedrock: cần bản A – B". **Không** có khung cảnh báo Geyser màu vàng |
| A5 | Tab Log Server | Có dòng `Started Geyser on UDP port 19132` và `Built-in signaling started … NetherNet on UDP port 19133` |
| A6 | Chạy lại `CrossplayHost.exe` khi đang chạy | Không mở bản thứ hai, chỉ đưa cửa sổ giao diện lên |

## B. Cùng Wi-Fi (chế độ LAN)
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| B1 | PC-A: TLauncher → Nhiều người chơi | Server hiện trong mục LAN, vào được |
| B2 | PC-B: TLauncher (cùng bản X) → Nhiều người chơi | Server tự hiện trong mục LAN. Nếu không, thêm thủ công IP "Cùng Wi-Fi" |
| B3 | Điện thoại: Servers → Thêm máy chủ → IP + cổng 19132 | Vào được, tên có dạng `.Gamertag`. Tab Người chơi hiện 📱 |
| B4 | Hai người chơi Java + Bedrock gặp nhau trong game | Thấy nhau, chat được |
| B5 | Tab Người chơi: OP cho người chơi Bedrock, Kick một người | Lệnh có hiệu lực |
| B6 | PC-B dùng TLauncher bản thấp hơn X (vd. 1.21.11) | Vẫn vào được nhờ ViaBackwards |

## C. Khác mạng – playit.gg (điện thoại dùng 4G, PC-B dùng 4G hoặc mạng khác)
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| C1 | Khi server **đang chạy**, chọn chế độ 🌍 playit.gg | Server **không** khởi động lại. Log Mạng: "Đã bật whitelist…" |
| C2 | Bấm "Mở trang liên kết playit.gg", đăng nhập, bấm Approve | Trạng thái chuyển "Đang kết nối" rồi "Đã kết nối" |
| C3 | Đợi ~1 phút | Bảng tunnel hiện tunnel Java + Bedrock, khung "Gửi cho bạn bè" có địa chỉ playit. Nếu app không tự tạo được tunnel thì làm theo hướng dẫn tạo tay trong app, sau đó địa chỉ tự hiện |
| C4 | Tab Người chơi: thêm tên Java của PC-B và gamertag của điện thoại vào whitelist | Hiện trong danh sách |
| C5 | PC-B (4G) vào bằng địa chỉ Java playit | Vào được |
| C6 | Điện thoại (4G) vào bằng địa chỉ + cổng Bedrock playit | Vào được |
| C7 | Một người **không** có trong whitelist thử vào | Bị chặn ("not whitelisted") |
| C8 | Đổi lại chế độ LAN khi đang có người chơi | Người chơi trong LAN không bị văng. playit tắt, whitelist tắt (nếu cài đặt không bật whitelist LAN) |

## D. Khác mạng – mở port
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| D1 | Chọn 🔧 Mở port | Hiện IP công cộng. UPnP: "đã tự mở port" hoặc "không có" |
| D2 | Nếu mạng bị CGNAT | Khung đỏ cảnh báo CGNAT và gợi ý dùng playit |
| D3 | Bấm "Kiểm tra port từ Internet" | Java/Bedrock: ✅ vào được (khi port đã mở) hoặc ❌ |
| D4 | Điện thoại 4G vào IP công cộng:19132 | Vào được khi D3 ✅ |

## E. World + tắt đúng cách
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| E1 | Đặt vài khối, bấm 💾 Sao lưu ngay | Có file zip trong danh sách |
| E2 | Bấm **Tắt server** | Log có `Saving chunks…`, sau đó "Server đã tắt". playit tắt **sau** khi server tắt |
| E3 | Khôi phục bản sao lưu → Mở server | World trở lại như lúc sao lưu |
| E4 | Đóng cửa sổ đen khi server đang chạy | Java và playit tắt theo (không còn trong Task Manager) |

## F. Điều khiển từ xa
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| F1 | Bật Điều khiển từ xa, mở `http://IP:25600` trên điện thoại cùng Wi-Fi | Hiện ô nhập PIN |
| F2 | Nhập sai 5 lần | Bị khoá 1 phút |
| F3 | Nhập đúng PIN | Bật/tắt server, xem log, thêm whitelist được. Không thấy mã PIN, không có nút tường lửa |

## Đã kiểm tra tự động trên Linux (12/2026)
- Tải thật: Temurin 25, Paper 26.3 (build 273, kiểm tra sha256), Geyser 2.12.2-b1333, Floodgate b141, ViaVersion/ViaBackwards 5.13.0 (kiểm tra sha512).
- Server khởi động. Geyser được cấu hình lần đầu và `geyser reload` chạy đúng. App đọc được dải `Bedrock: 26.40 - 26.70`.
- RakNet ping UDP 19132 trả MOTD đúng. Status ping Java TCP 25565 trả `Paper 26.3`. Gói LAN `[MOTD]…[AD]25565[/AD]` được phát.
- Whitelist/OP qua API ghi vào `whitelist.json` / `ops.json`. Sao lưu → tắt → khôi phục → mở lại chạy được.
- Chế độ mở port: lấy được IP công cộng, báo đúng khi không có UPnP. Chế độ playit: tạo được link claim.

**Chưa kiểm tra được ở môi trường build** (cần làm theo các bước A–F trên máy thật):
- Client Minecraft thật (Java/Bedrock) vào server.
- Duyệt claim playit và tự tạo tunnel.
- UPnP trên router thật.
- Hành vi riêng của Windows: tường lửa, cửa sổ Edge, tắt tiến trình con khi đóng cửa sổ.

## G. App Android v1 (điều khiển từ xa)
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| G1 | Cài `CrossplayHost.apk` (cho phép cài ứng dụng không rõ nguồn gốc) | Cài được. Android 14+ có thể cảnh báo "ứng dụng dành cho Android cũ", bấm vẫn cài |
| G2 | PC: bật Điều khiển từ xa + mở tường lửa. Điện thoại: mở app → Tìm máy tính | PC hiện trong danh sách (tên máy, IP, trạng thái server) |
| G3 | Chạm vào PC → nhập PIN | Hiện bảng điều khiển giống trên PC, có nút ⇄ Đổi máy |
| G4 | Bấm Mở server / Tắt server từ điện thoại | PC phản hồi đúng |
| G5 | Bấm ➕ Thêm vào Minecraft | Minecraft mở ra và thêm server vào tab Máy chủ |
| G6 | Tab World → Tải về một bản sao lưu | File zip nằm trong thư mục Download |
| G7 | Tab World → chọn file zip để khôi phục | Tải lên thành công |
| G8 | Tắt app rồi mở lại | Tự vào thẳng bảng điều khiển, không hỏi lại PIN |
| G9 | Tắt Crossplay Host trên PC | App hiện "Không kết nối được máy tính" với nút Thử lại / Chọn máy khác |

## H. App Android v2 – chạy server trên điện thoại (thử nghiệm)
Điều kiện: Release `jre25-android` đã có file `jre25-android-arm64.tar.xz`. File này do workflow "JRE 25 cho Android" trên GitHub tạo ra (chạy khoảng 1–2 giờ).

| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| H1 | Màn hình chính → "Chạy server trên máy này" | Hiện số GB RAM và các cảnh báo. Máy dưới 3,5 GB bị chặn |
| H2 | Bấm Bắt đầu | Hỏi "Không tối ưu pin" → Cho phép. Có thông báo "Crossplay Host đang chạy". Bảng điều khiển mở ra |
| H3 | Bấm ▶ Mở server | Lần đầu tải Java Android → Paper → plugin. Sau đó trạng thái "Đang chạy" |
| H4 | Log Server | Có dòng `Started Geyser on UDP port 19132` và "Bedrock: cần bản …". Không có cảnh báo Geyser màu vàng |
| H5 | Máy tính khác cùng Wi-Fi: TLauncher → server tự hiện trong mục LAN hoặc thêm IP điện thoại | Vào được |
| H6 | Điện thoại khác: Minecraft PE → Servers → Thêm IP điện thoại + 19132 | Vào được |
| H7 | Tắt màn hình 10 phút rồi bật lại | Server vẫn chạy, người chơi không bị văng |
| H8 | Thông báo → "Tắt server" | Log có "Saving chunks", thông báo biến mất |
| H9 | Mở lại → chạy server lần 2 | Không tải lại Java/Paper, khởi động nhanh hơn |
| H10 | Nếu H3 lỗi | Chụp tab Log Server (nhất là dòng lỗi đầu tiên khi chạy Java) và gửi lại |

## I. Plugin
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| I1 | Tab 🧩 Plugin → Gợi ý → Cài **CoreProtect** | Báo "Đã cài", hiện trong mục Đã cài |
| I2 | Khi server đang chạy, cài thêm một plugin | Hiện khung vàng "cần khởi động lại" → bấm ↻ → server khởi động lại, log có `Enabling CoreProtect` |
| I3 | Cài **WorldGuard** | Tự cài kèm **WorldEdit** |
| I4 | Người chơi Bedrock gõ lệnh của plugin (vd `/co i`) | Hoạt động như người chơi Java |
| I5 | Tắt rồi Gỡ một plugin, khởi động lại | Plugin không còn được nạp |

## J. iPhone (Safari)
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| J1 | PC bật Điều khiển từ xa → iPhone quét QR bằng Camera | Safari mở trang nhập PIN |
| J2 | Nhập PIN → bật/tắt server, xem log, thêm whitelist | Hoạt động như trên PC |
| J3 | Chia sẻ → Thêm vào MH chính → mở từ biểu tượng | Mở toàn màn hình, có icon Crossplay |
| J4 | Bấm ➕ Thêm vào Minecraft (nếu iPhone có Minecraft) | Minecraft mở và thêm server (chưa chắc chắn trên iOS) |
| J5 | iPhone 6 (iOS 12) | Trang hiển thị và bấm được nút (kiểm tra tương thích Safari 12) |

## K. Chạy 24/7 (Windows)
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| K1 | Tab 🕒 24/7: tick "Tự khởi động lại", Lưu. Mở Task Manager → kết thúc tiến trình `java.exe` | Log: "Server sập… Tự khởi động lại sau 5s", sau ~1 phút server chạy lại, mục "Tự khởi động lại" tăng 1 |
| K2 | Kết thúc `java.exe` liên tục 6 lần trong 15 phút | Lần thứ 6: báo lỗi đỏ, **không** tự mở lại nữa. Bấm ▶ Mở server thì chạy lại bình thường |
| K3 | Kết thúc `java.exe` rồi bấm ■ Tắt server trong vòng 5 giây | Server không tự mở lại |
| K4 | Chờ 2–3 phút khi server đang chạy | Hiện TPS (vd. 19.8 / 20). Dòng `TPS from last…` không hiện trong Log Server |
| K5 | Đặt "Khởi động lại mỗi ngày" = giờ hiện tại + 2 phút, khi có người chơi | Người chơi nhận tin "khởi động lại sau 1 phút", rồi server lưu world và mở lại |
| K6 | Đặt "Sao lưu mỗi 1 giờ", giữ 2 bản. Chờ 3 giờ (hoặc đổi giờ hệ thống) | Có tối đa 2 bản sao lưu tự động; bản tự tạo và bản tải lên không bị xoá |
| K7 | Tick "Chạy khi đăng nhập Windows" + "Tự mở server". Đăng xuất rồi đăng nhập lại | Không hiện cửa sổ đen; ~1–2 phút sau điện thoại vào được server. Bấm đúp exe thì mở giao diện |
| K8 | Tick "Không cho máy ngủ", để máy 30 phút không động vào (cài sleep sau 10 phút) | Máy không ngủ, màn hình có thể tắt, người chơi không bị văng |
| K9 | ⏻ Thoát Crossplay Host | Server lưu world và tắt, không còn `java.exe` trong Task Manager |

## L. Mod
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| L1 | Tab 🧱 Mod → Mod cho máy chơi → Cài **Sodium** → ① Cài Fabric cho TLauncher → ② Chép mod vào TLauncher | Có thư mục `%APPDATA%\.minecraft\versions\fabric-loader-…` và file `sodium.jar` trong `mods` |
| L2 | Mở TLauncher | Thấy phiên bản `fabric-loader-…-26.3`. Mở được game, trong game có Sodium (F3 ghi "Sodium") |
| L3 | Vào server Paper (đang chạy) bằng phiên bản Fabric + Sodium ở máy chơi | Vào được bình thường |
| L4 | Tắt server → chọn **Fabric** → Mở server | Lần đầu tải Fabric + mod lõi (3–5 phút). Trạng thái "Đang chạy", khung xanh ghi Java 26.3 + dải Bedrock |
| L5 | Điện thoại vào server Fabric (Servers → Add Server) | Vào được như bản Paper |
| L6 | Cài mod server (Lithium) → ↻ Khởi động lại | Log có `lithium`; người chơi vào lại bình thường |
| L7 | Tìm một mod có nhãn "TLauncher phải cài mod này", cài lên server | Mod tự xuất hiện trong **Gói mod máy chơi**. Người chơi PC thiếu mod bị từ chối, có mod thì vào được |
| L8 | Whitelist một tên Java có chữ hoa (vd. `HocSinh01`), bật whitelist | Người chơi TLauncher đúng tên đó vào được, người lạ bị từ chối |
| L9 | Bật **Hydraulic** → khởi động lại server | Log có "Hydraulic … Converting pack". Điện thoại vào được (ghi lại mod nào hiện được/không) |
| L10 | ⬇ Tải gói mod (.zip) → giải nén trên máy bạn → làm theo `HUONG-DAN.txt` | Máy đó có mod và vào được server |
| L11 | Chuyển lại Paper | Mở server Paper bình thường, world còn nguyên |

## M. Nâng cấp / dữ liệu cũ
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| M1 | Dùng bản cũ: tạo world, liên kết playit. Giải nén bản mới sang thư mục khác, chạy | Hiện khung vàng "Đây là thư mục dữ liệu mới" kèm đường dẫn dữ liệu cũ (có world, có khoá playit) |
| M2 | Bấm **Dùng dữ liệu này** | App tự khởi động lại (cửa sổ giao diện tải lại sau vài giây). Cài đặt, world, playit y như bản cũ; file `datadir.txt` xuất hiện cạnh exe mới |
| M3 | Bật chế độ playit và mở server | Dùng đúng tunnel cũ (cùng địa chỉ), không đòi liên kết lại |
| M4 | Đóng app, mở lại | Không còn khung vàng, vẫn dùng dữ liệu cũ |
| M5 | Xoá `datadir.txt`, mở lại | Quay về thư mục dữ liệu cạnh exe (trống) và khung vàng lại hiện |

## N. Bấm dồn dập
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| N1 | Khi server đang chạy, bấm ↻ Khởi động lại 3 lần liên tiếp | Server khởi động lại **một** lần, không có dòng `LỖI`, chỉ 1 tiến trình java.exe. Log ghi "bỏ qua yêu cầu trùng" |
| N2 | Bấm ■ Tắt server rồi ngay lập tức ▶ Mở server | Lệnh Mở bị từ chối cho tới khi server tắt hẳn; trạng thái không bao giờ báo "Lỗi" khi server vẫn chạy |
| N3 | Bấm Khởi động lại và Mở server cùng lúc | Kết quả cuối là "Đang chạy", đúng một tiến trình |

## H2. Điện thoại – lỗi hay gặp
| # | Tình huống | Kết quả mong đợi |
|---|---|---|
| H11 | Chạy server trên điện thoại bằng APK mới | Không còn lỗi "Unsupported Java detected (25.0.6-internal)"; log có `Done (` |
| H12 | Server tắt ngay khi mở (vd. đặt RAM quá lớn) | Thử lại 1 lần rồi dừng, thông báo lỗi nêu nguyên nhân bằng tiếng Việt, không lặp 5–7 lần |

## O. Độ trễ
| # | Thao tác | Kết quả mong đợi |
|---|---|---|
| O1 | Server đang chạy, chế độ LAN → bấm 📶 Đo độ trễ | "Server phản hồi nhanh (… ms trên máy này)" |
| O2 | Chế độ playit, tunnel Java đã có địa chỉ → Đo độ trễ | Hiện số ms qua tunnel và nhận xét tốt / chấp nhận / chậm. So với ping bạn bè thấy trong danh sách server |
| O3 | Server đang lag (nhiều người, tầm nhìn cao) → Đo | Kết luận "lag đến từ chính server", kèm gợi ý giảm tầm nhìn |
| O4 | Nhật ký Server khi mở | Có dòng "Dùng 15 tham số JVM khuyến nghị của PaperMC…". Server khởi động bình thường |
| O5 | Windows: Task Manager → java.exe và playit | Mức ưu tiên (Priority) là "Above normal" |
