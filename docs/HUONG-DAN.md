# Crossplay Host – Hướng dẫn sử dụng

Một nút bấm để bạn bè dùng **Minecraft Java (TLauncher)** và **Minecraft Bedrock (điện thoại)** chơi chung một world.

## Mở server lần đầu
1. Giải nén `CrossplayHost-Windows.zip` vào một thư mục riêng, ví dụ `D:\CrossplayHost`. Không chạy thẳng từ trong file zip.
2. Chạy `CrossplayHost.exe`. Một cửa sổ đen (đừng tắt nó) và cửa sổ giao diện sẽ cùng mở ra.
   - Nếu Windows hiện "Windows protected your PC", bấm **More info → Run anyway**.
3. Bấm **🛡 Mở tường lửa Windows** ở cuối trang và chọn **Yes**. Chỉ cần làm một lần.
4. Bấm **▶ Mở server**. Lần đầu app tự tải khoảng 200 MB (Java, server Paper, Geyser, Floodgate, ViaVersion), sau đó khởi động mất 1–2 phút.
5. Khi trạng thái là **Đang chạy**, gửi địa chỉ ở khung **📨 Gửi cho bạn bè** cho các bạn.

## Chọn chế độ mạng
| Chế độ | Khi nào dùng | Cần làm gì |
|---|---|---|
| 🏠 **Cùng mạng (LAN)** | Mọi người dùng chung một Wi-Fi | Không cần làm gì thêm |
| 🌍 **playit.gg** | Bạn bè ở nhà khác hoặc dùng 4G | Lần đầu bấm **Mở trang liên kết playit.gg**, tạo tài khoản miễn phí rồi bấm **Approve**. Nếu địa chỉ không tự hiện, tạo 2 tunnel theo hướng dẫn trong app |
| 🔧 **Mở port** | Router nhà bạn cho phép mở port | App tự thử mở port qua UPnP. Nếu không được, mở tay 4 port theo hướng dẫn, rồi bấm **Kiểm tra port** |

Đổi chế độ không cần tắt server. Khi chọn một trong hai chế độ "khác mạng", **whitelist tự bật**: vào tab **👥 Người chơi** để thêm tên bạn bè.

## Vào game
**Điện thoại (Bedrock):**
1. Chơi → tab **Máy chủ (Servers)** → **Thêm máy chủ**.
2. Nhập địa chỉ và cổng như trên màn hình.
3. ⚠ **Đừng** bấm vào mục "Trò chơi LAN" ở tab Bạn bè.
4. Minecraft phải **đăng nhập tài khoản Microsoft (Xbox)**. Phiên bản phải nằm trong dải app hiển thị khi server chạy, ví dụ "Bedrock: cần bản 26.40 – 26.70".
5. **Điện thoại chưa cập nhật được (bản 26.30 – 26.52)?** Vào tab **⚙ Cài đặt** → mục "Minecraft PE (Bedrock) của người chơi điện thoại" → chọn **Bản cũ 26.30 – 26.52** → Lưu → tắt rồi mở lại server. Server sẽ dùng Java 26.3, và người chơi Bedrock 26.60 trở lên sẽ **không** vào được ở chế độ này.

**Máy tính (TLauncher):**
1. Chọn đúng bản Minecraft như app ghi (ví dụ 26.3). Nhờ ViaVersion, các bản gần đó cũng thường vào được.
2. Vào **Nhiều người chơi**:
   - Cùng Wi-Fi: server tự hiện trong mục LAN. Trên chính máy chạy server thì thêm địa chỉ `localhost`.
   - Khác mạng: nhập địa chỉ Java mà bạn gửi.

## Whitelist và quản trị
- **Java:** nhập đúng tên trong TLauncher.
- **Bedrock:** chọn "Bedrock", nhập gamertag Xbox, không cần dấu chấm. Trong game, tên họ có dấu chấm ở đầu, ví dụ `.TenXbox`.
- **OP / Kick:** dùng ngay trong danh sách người online.

## Ping cao khi dùng playit miễn phí – nên làm gì
Ping của bạn bè = đường từ nhà họ → máy chủ playit + đường từ máy chủ playit → máy bạn. **Gói playit miễn phí không cho chọn vùng đặt tunnel hay đổi đường kết nối của agent** (đó là tính năng trả phí của playit), nên app không đổi được phần này. Cái bạn làm được:
1. Vào tab Mạng → bấm **📶 Đo độ trễ**. App cho biết lag là do **mạng playit** hay do **chính server**, kèm gợi ý phù hợp.
2. Nếu đường playit chậm: máy host dùng **dây mạng** thay vì Wi-Fi; tắt VPN và các chương trình đang tải nặng.
3. Bạn bè ở **cùng khu vực** với bạn: dùng chế độ **Khác mạng – mở port** (kết nối thẳng, thường ping thấp hơn); cùng nhà thì dùng **Cùng mạng (LAN)**.
4. Nếu lag đến từ server (TPS dưới 18): giảm **Tầm nhìn** xuống 6, cho server thêm RAM, đừng vừa host vừa chạy chương trình nặng.
- Từ bản này server dùng bộ tham số JVM **do chính PaperMC khuyến nghị cho từng phiên bản** (ít khựng hơn) và trên Windows được ưu tiên CPU cao hơn bình thường, nên đỡ giật khi bạn vừa host vừa chơi trên cùng máy.

## Nâng cấp lên bản mới mà không mất world và tunnel playit
Mọi dữ liệu (world, cài đặt, khoá playit, mod…) nằm trong thư mục `CrossplayHost-data` **cạnh `CrossplayHost.exe`**. Giải nén bản mới sang thư mục khác thì thư mục này không đi theo, nên server trông như "mới tinh" và playit đòi liên kết lại (tunnel cũ gắn với khoá cũ).

**Cách 1 – tự động (khuyên dùng):** mở `CrossplayHost.exe` bản mới. Nếu app thấy dữ liệu của bản cũ (trong Downloads, Desktop, Documents, cạnh thư mục hiện tại, hoặc ổ C–G) sẽ hiện khung vàng **"Đây là thư mục dữ liệu mới"**. Bấm **Dùng dữ liệu này**: app tự khởi động lại và dùng tiếp dữ liệu cũ ngay tại chỗ (không chép, không xoá). Thông tin này lưu trong file `datadir.txt` cạnh exe; xoá file đó là quay về thư mục dữ liệu mặc định.

**Cách 2 – thủ công:** chép nguyên thư mục `CrossplayHost-data` cũ sang cạnh `CrossplayHost.exe` mới.

**Lần sau:** nâng cấp bằng cách chép đè `CrossplayHost.exe` mới vào đúng thư mục cũ.

### Dùng lại tunnel của một app playit khác
Nếu tunnel được tạo bằng app playit riêng (không phải Crossplay Host) thì nó thuộc agent khác. Vào tab Mạng → **Khác mạng – playit.gg** → mục **"Đã có tunnel playit cũ?"** → **🔍 Tìm playit cũ trên máy này** → **Dùng khoá này** (hoặc dán khoá vào ô bên dưới). Tắt app playit cũ trước vì mỗi khoá chỉ chạy được ở một nơi. Nếu tunnel trỏ sai cổng, app sẽ cảnh báo: sửa "Local Port" trên playit.gg thành 25565 (Java) và 19132 (Bedrock).

## Chạy 24/7 (tab 🕒 24/7)
- **Tự khởi động lại** khi server sập hoặc treo (Crossplay kiểm tra server mỗi 30 giây; không phản hồi ~3 phút thì buộc dừng và mở lại). Nếu sập hơn 5 lần trong 15 phút, app dừng thử lại và báo lỗi để không lặp vô hạn. Bấm ▶ Mở server để thử lại.
- **Tự mở server** khi chạy Crossplay Host + **Chạy khi đăng nhập Windows** (chạy ngầm, không hiện cửa sổ đen): bật máy là server tự lên. Muốn mở lại giao diện thì bấm đúp `CrossplayHost.exe`. Muốn thoát hẳn thì bấm **⏻ Thoát Crossplay Host**.
- **Không cho máy ngủ** khi server đang chạy.
- **Khởi động lại hằng ngày** (vd. 04:30): báo người chơi trước 1 phút, lưu world rồi mở lại.
- **Sao lưu tự động** mỗi N giờ, giữ lại số bản mới nhất bạn chọn.
- Trang này còn hiện thời gian chạy liên tục, TPS (độ mượt, tối đa 20), số lần tự khởi động lại và lần sao lưu gần nhất.
- **Điều kiện để thật sự 24/7:** máy tính phải bật suốt, cắm điện, đã đăng nhập Windows (có thể đặt tự đăng nhập), và đặt Nguồn → "Không bao giờ ngủ khi cắm điện". Mất điện hoặc mất mạng thì server dừng.

## Mod (tab 🧱 Mod) – cài trên server hoặc trên TLauncher, tuỳ bạn
Có **hai nơi** để cài mod, và bạn chọn cái nào cũng được:

**① Mod ở máy chơi (TLauncher)** – tăng FPS, bản đồ nhỏ, shader… Không cần server Fabric, điện thoại không bị ảnh hưởng.
1. Tab 🧱 Mod → mục **Mod cho máy chơi** → tìm hoặc bấm **Cài** ở mod gợi ý (vd. Sodium).
2. Bấm **① Cài Fabric cho TLauncher** (một lần cho mỗi phiên bản Minecraft), rồi **② Chép mod vào TLauncher**.
3. Mở TLauncher, chọn phiên bản có tên `fabric-loader-…` và vào chơi.
- Bạn bè dùng máy khác: bấm **⬇ Tải gói mod (.zip)** rồi gửi cho họ (trong zip có hướng dẫn).

**② Mod ở server** – mod thay đổi thế giới, quái, khối… cho cả nhóm.
1. Tab 🧱 Mod → chọn **Fabric – dùng Mod** (cần tắt server trước) → bấm Mở server.
2. Mục **Mod cài trên server** → cài mod → **↻ Khởi động lại server**.
3. Mod nào ghi **"TLauncher phải cài mod này"** thì app **tự thêm vào gói máy chơi**. Người chơi PC làm như ở mục ① (hoặc nhận file zip).
- **Mod nào dùng được cho CẢ PC lẫn điện thoại?** Chỉ các mod **chạy hoàn toàn phía server** (khi tìm kiếm có chữ "máy chơi: không dùng" hoặc "tuỳ chọn", **không** có nhãn vàng "TLauncher phải cài mod này"). Nhóm này người chơi không phải cài gì. Đã thử với Minecraft 26.3: **Right Click Harvest** (thu hoạch bằng chuột phải), **Terralith** (biome mới cho thế giới mới), **Lithium** (giảm lag). Thường gặp thêm: mod tối ưu, quản lý server, datapack công trình/cấu trúc, WorldEdit.
- **Điện thoại (Bedrock) không chạy được mod Java.** Mod chỉ chạy phía server (tối ưu, quản lý…) thì không ảnh hưởng gì. Mod thêm khối/vật phẩm mới thì điện thoại sẽ không thấy đúng, trừ khi bật **Hydraulic** (thử nghiệm: mod đơn giản có thể hiện được, mod phức tạp thường lỗi).
- Server Fabric **không chạy plugin** (tab 🧩). World dùng chung với Paper, đổi qua lại được.
- Whitelist/OP trên Fabric: người chơi Java có chữ **hoa** trong tên được app xử lý riêng cho đúng. Riêng **OP / Cấm** chỉ dùng được khi người đó đang **online**.

## Plugin (thêm tính năng cho cả nhóm)
Tab **🧩 Plugin**: chọn plugin gợi ý hoặc tìm theo từ khoá → **Cài** → bấm **↻ Khởi động lại server**.
- Plugin chạy trên server nên **cả TLauncher lẫn điện thoại** đều dùng được, không ai phải cài thêm gì.
- App tự chọn bản plugin hợp với phiên bản server. Nếu plugin chưa ghi rõ hỗ trợ phiên bản đó, app sẽ báo "có thể vẫn chạy".
- Plugin cần plugin khác đi kèm (vd. WorldGuard cần WorldEdit) sẽ được cài tự động.
- **Mod Java (Forge/Fabric) không chơi chung được với điện thoại.** Hãy tìm plugin có chức năng tương tự.

## iPhone / iPad
- **Chơi:** Minecraft (Bedrock) trên iPhone vào server giống Android: tab Servers → Add Server → địa chỉ + cổng. Phiên bản Minecraft phải nằm trong dải app hiển thị.
- **Điều khiển server trên máy tính:**
  1. Bật Điều khiển từ xa trên PC.
  2. Trên iPhone: quét mã QR bằng Camera, hoặc mở Safari và gõ `http://IP-máy:25600`.
  3. Nhập mã PIN.
  4. Bấm nút Chia sẻ → **Thêm vào MH chính** để có biểu tượng như app.
- iPhone **không chạy được server** (iOS không cho chạy Java/chạy nền). Hãy dùng máy tính hoặc điện thoại Android làm server.
- **iPhone 6/6 Plus** chỉ lên được iOS 12. Giao diện điều khiển đã được viết để chạy trên Safari iOS 12. Nhưng Minecraft bản mới có thể không còn cài được trên iOS 12 (xem yêu cầu trên App Store). Khi đó iPhone 6 chỉ dùng để điều khiển server, không vào chơi được.

## World
- **💾 Sao lưu ngay** làm được cả khi server đang chạy. File backup nằm trong `CrossplayHost-data\backups`.
- **Khôi phục:** tắt server, rồi bấm **Khôi phục** ở bản sao lưu cần dùng, hoặc chọn một file `.zip` world của bạn.

## Tắt server
Bấm **■ Tắt server** và đợi chữ "Đang tắt" biến mất, rồi mới đóng cửa sổ đen. Bấm tắt trước như vậy thì world được lưu đầy đủ.

## Điều khiển từ điện thoại
Tab **📱 Điều khiển từ xa** → bật lên → dùng địa chỉ `http://IP-máy:25600` và mã PIN 6 số. Mở bằng app Crossplay Host trên Android hoặc bằng trình duyệt điện thoại, khi điện thoại dùng chung Wi-Fi với máy tính.
