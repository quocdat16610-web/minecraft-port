# Giới hạn đã biết

## Phiên bản
- **Geyser chỉ hỗ trợ một dải Bedrock mới** (12/2026: Bedrock 26.40–26.70). App hiển thị dải này sau khi server chạy.
- **Chế độ Bedrock cũ** (Cài đặt): ghim Geyser 2.12.0-b1272 → Bedrock **26.30–26.52**, server bắt buộc Java 26.3. Đã kiểm tra trên server thật. Bản Geyser này không còn nhận bản sửa lỗi, và người chơi Bedrock 26.60+ không vào được. Build 1273 (26/10/2026) là bản đầu tiên bỏ 26.30.
- App chọn bản Java **mới nhất vừa có Paper STABLE vừa có trong danh sách Geyser hỗ trợ trên Modrinth** (12/2026: 26.3). Bản Paper alpha/beta (vd. 26.4) bị khoá trong danh sách. Bản 26.2 hiện không có trong danh sách Geyser trên Modrinth nên cũng bị khoá.
- Minecraft 26.x cần **Java 25**, nên app luôn tải JRE Temurin 25 (không phải 21 như yêu cầu ban đầu). JRE 25 chạy được cả các bản 1.20.5+.
- Hạ phiên bản server: world và thư mục `config` do bản mới hơn tạo sẽ được cất sang `backup-*`, server tạo world mới (Minecraft không mở được world của bản mới hơn).

## Mạng
- **Geyser cần Internet lúc bật server** (lấy dữ liệu xác thực từ Microsoft). Không có Internet thì Geyser tự tắt: người chơi Java vẫn vào được, Bedrock thì không. App sẽ hiện cảnh báo.
- Geyser chạy `transport: both`: RakNet (UDP 19132), signaling NetherNet (TCP 19132) và NetherNet media (UDP 19133).
- Mục **"Trò chơi LAN" ở tab Bạn bè của Bedrock**: Bedrock 26.x vào mục này qua NetherNet. Lỗi NetherNet đã gặp trước đây có thể do lúc đó chỉ mở UDP 19132 trên tường lửa. Bản này đã mở thêm TCP 19132 và UDP 19133, nhưng **chưa kiểm tra được với client thật**. Hướng dẫn trong app vẫn khuyên vào bằng tab Servers.
- **playit.gg:** app chỉ tạo tunnel `minecraft-bedrock` (UDP → 19132, tức RakNet). NetherNet qua playit (tunnel type `nethernet-with-signaling`) chưa được hỗ trợ. Nếu Bedrock bản mới chỉ dùng NetherNet khi "Thêm máy chủ", người chơi Bedrock ở mạng khác có thể không vào được qua playit. Cần test thực tế (TESTING.md, bước C6).
- **Tự tạo tunnel playit** dùng khoá agent gọi `/tunnels/create`. API này có thể yêu cầu đăng nhập tài khoản. Khi đó app hiện hướng dẫn tạo tunnel trên web, rồi tự đọc địa chỉ qua `/agents/rundata` (không cần dán tay).
- playit agent chạy bằng named pipe riêng (`\\.\pipe\crossplay-host-playit`) để không đụng bản playit đã cài sẵn. Chưa kiểm tra trên Windows thật.
- **Mở port trực tiếp:** không có tác dụng khi bị CGNAT (hay gặp với 4G và một số nhà mạng). App phát hiện bằng cách so IP router (UPnP) với IP công cộng (ipify). Nếu router không hỗ trợ UPnP thì không phát hiện được. Kiểm tra port dùng dịch vụ bên ngoài `api.mcsrvstat.us`.

## Bảo mật
- Server chạy `online-mode=false` (vì TLauncher dùng tài khoản offline) nên **tên Java giả mạo được**. Whitelist chỉ chặn tên lạ, không chặn được người biết tên trong whitelist. Nếu mở ra Internet lâu dài, hãy bật **AuthMe** (Cài đặt → thử nghiệm).
- AuthMe (Modrinth `authmereloaded`) chưa được kiểm tra với Paper 26.3 và chưa cấu hình bỏ qua người chơi Floodgate (Bedrock đã được Xbox xác thực).
- Người chơi Bedrock đã được Xbox xác thực qua Geyser/Floodgate (`validate-bedrock-login: true`).
- Điều khiển từ xa: HTTP thường (không mã hoá) trong mạng LAN, có mã PIN 6 số, khoá 1 phút sau 5 lần sai. Chỉ nên bật khi ở mạng nhà.

## Windows
- File .exe chưa ký số nên SmartScreen sẽ cảnh báo. Chưa có icon/manifest riêng.
- Đóng cửa sổ đen thì Windows chỉ cho khoảng 5 giây để dọn dẹp, có thể không kịp lưu world. Hãy bấm **Tắt server** trước.
- Cửa sổ giao diện dùng Edge chế độ app. Không có Edge thì mở bằng trình duyệt mặc định.

## Mod / Fabric
- Server Fabric: Fabric 0.20.1 + Fabric API + **Geyser-Fabric** + **Floodgate (bản Fabric từ Modrinth)** + ViaFabric (+ Hydraulic nếu bật). Đã chạy thử thật với Minecraft 26.3 (Geyser báo "Java: 26.3, Bedrock: 26.40 – 26.70", chế độ Bedrock cũ 26.30–26.52 cũng chạy).
- **Mod chỉ lấy bản đúng phiên bản Minecraft** của server (Fabric không dùng chéo bản). Đổi phiên bản server thì mod cũ trong `mods/` có thể báo lỗi khi mở: hãy gỡ rồi cài lại.
- **Điện thoại không chạy được mod Java.** Hydraulic (1.0.0) còn rất sơ khai: cần Minecraft ≥ 26.3, chỉ chuyển một phần khối/vật phẩm; chưa kiểm tra với mod thật nào.
- **Whitelist/OP trên Fabric (Minecraft gốc, chế độ offline) hạ tên về chữ thường** nên UUID sai với tên có chữ hoa. Đã chứng minh bằng một client giả: lệnh gốc làm người chơi `JavaGuy` bị từ chối "not whitelisted". App tự ghi `whitelist.json` với UUID đúng cho Java. Lệnh **OP / deop / ban / pardon** theo tên không làm được khi người đó offline, nên app chỉ cho phép khi họ đang online.
- Trên Fabric, TPS được suy ra từ `tick query` (mspt), không phải số TPS thật của Paper.
- **TLauncher:** nút "Cài Fabric cho TLauncher" ghi profile `fabric-loader-…` vào `%APPDATA%\.minecraft\versions` (giống trình cài Fabric chính thức) và "Chép mod" ghi vào `%APPDATA%\.minecraft\mods`. **Chưa thử với TLauncher thật.** Nếu TLauncher của bạn dùng thư mục game khác, hãy chép tay từ file zip. Thêm nữa, TLauncher có thể không hiện phiên bản tự thêm; khi đó cài Fabric bằng trình cài chính thức tại fabricmc.net.
- Mod chỉ cài ở máy chơi mà server không có (vd. Sodium) vào được server Fabric lẫn Paper. Mod bắt buộc có ở cả hai phía thì người chơi PC thiếu mod sẽ bị từ chối khi vào.

## Độ trễ và playit miễn phí
- Theo mã nguồn playit-agent 2.1.0: đổi vùng của agent (`agents/routing/set`) trả lỗi `RequiresPremium`, tạo tunnel theo vùng trả lỗi `RegionRequiresPlayitPremium`. Gói miễn phí không chọn được vùng nên app **không thể giảm ping của đường playit**.
- Nút **Đo độ trễ** ping tới địa chỉ công cộng của chính tunnel từ máy bạn (khách → playit → máy bạn → khách). Con số này cho biết nửa phía máy bạn (≈ một nửa vòng đo); ping người chơi còn cộng thêm đường từ nhà họ tới playit. Nếu router chặn tự kết nối vào địa chỉ công cộng của mình, phép đo qua tunnel sẽ báo "không đo được". Chưa thử với tunnel playit thật; phần Judge/đo ping được kiểm thử trên server cục bộ và server giả.
- Bộ cờ JVM lấy từ API PaperMC (`java.flags.recommended`), lọc chỉ giữ cờ `-XX` hợp lệ, bỏ `AlwaysPreTouch`. Chỉ áp dụng cho Paper trên máy tính (không dùng cho Fabric và Android). Ưu tiên tiến trình "Above Normal" chỉ có trên Windows, chưa thử trên Windows thật.

## Thư mục dữ liệu
- Tìm dữ liệu cũ bằng cách quét tối đa 3 cấp thư mục (giới hạn 4 giây) trong: cạnh thư mục exe, Downloads/Desktop/Documents và gốc ổ C–G. Để ở nơi khác thì chép tay thư mục `CrossplayHost-data` hoặc tạo file `datadir.txt` cạnh exe chứa đường dẫn đầy đủ.
- Chọn dữ liệu cũ sẽ **tự khởi động lại app** (server đang chạy được lưu và tắt trước). Đã thử bằng giả lập trên Linux (bản mới ở thư mục khác → tìm thấy → khởi động lại → dùng đúng cài đặt cũ, một tiến trình). Chưa thử trên Windows thật.
- Thư mục dữ liệu mới (trống) vẫn còn trên đĩa sau khi chuyển; có thể xoá tay.

## playit: dùng lại khoá cũ
- Tìm khoá ở các đường dẫn mặc định (theo mã nguồn playit-agent 2.1.0): `%PROGRAMDATA%\playit_gg`, `%LOCALAPPDATA%\playit_gg`, `%APPDATA%\playit_gg`, và `playit.toml` trong Downloads/Desktop/Documents; Linux/macOS tương tự. Chưa thử trên Windows có playit thật.
- Chỉ nhận khoá khi playit.gg xác nhận được (cần Internet). Hai chương trình dùng chung một khoá sẽ tranh nhau kết nối; phải tắt cái còn lại.
- Tunnel cũ có địa chỉ trỏ vào cổng khác 25565/19132 thì app chỉ cảnh báo, chưa tự sửa được trên playit.gg.

## Java trên điện thoại (Android)
- JRE 25 cho Android do dự án tự build nên `java.version` là `25.0.6-internal`. Paper kiểm tra chuỗi này và **từ chối khởi động** nếu chứa dấu `-` ("Unsupported Java detected… non official"). App truyền `-DPaper.IgnoreJavaVersion=true` (cờ do chính Paper cung cấp, đọc từ mã Paper 26.3) khi chạy trên Android. Chưa thử trên điện thoại thật; bản Java này là bản không phải GA nên có thể còn lỗi khác.
- Server tắt ngay khi vừa mở (dưới 30 giây) 2 lần liên tiếp thì app **dừng tự khởi động lại** và hiện nguyên nhân nếu nhận ra (Java không được chấp nhận, thiếu RAM, cổng bận, mod/plugin lỗi, thư mục có dấu `!`/`+`…).

## Nhật ký server
- Dòng `Player … standing on air - force-sending blocks below` do **Minecraft gốc** ghi (hàm `forceSendPlayerSupportBlocks`, mỗi 10 giây với người chơi đang bay hoặc lơ lửng). Chỉ là thông tin, không phải lỗi; Crossplay Host ẩn dòng này khỏi nhật ký. Nếu thấy nó lặp lại khi người chơi đứng trên mặt đất kèm dòng `Can't keep up!`, server đang lag: giảm tầm nhìn hoặc tăng RAM.
- Bấm **Khởi động lại** nhiều lần liên tiếp chỉ có lần đầu được xử lý, các lần trùng bị bỏ qua (có ghi trong log). Lệnh **Mở server** khi server đang tắt dở sẽ bị từ chối; hãy đợi trạng thái về "Chưa mở".

## Mod chạy chung PC + điện thoại
- Đã chạy thật trên Fabric 26.3: Right Click Harvest (kèm JamLib), Terralith (kèm Lithostitched) cùng Geyser-Fabric + Hydraulic; một người chơi PC **không cài mod nào** qua được bước đăng nhập (chưa vào thử trong game). Modrinth đánh dấu JamLib là "máy chơi bắt buộc" nhưng server vẫn nhận client không có nó; app không tự thêm thư viện phụ thuộc vào gói máy chơi.
- Terralith chỉ tác động lên **phần thế giới chưa được tạo**. Điện thoại không có biome tuỳ chỉnh của Java nên màu cỏ/nước/sương có thể khác (chưa kiểm tra bằng client Bedrock thật).
- Mod đổi luật chơi theo cách client cần biết (giao diện mới, khối/vật phẩm mới) vẫn không hiện đúng trên điện thoại.

## Chạy 24/7
- Chỉ chạy được khi **máy tính bật suốt**. Chạy khi mở Windows dùng khoá Registry `HKCU\...\Run`, nên cần **đăng nhập** Windows (không chạy ở màn hình đăng nhập). Chưa có chế độ Windows Service.
- Phát hiện treo bằng cách ping status Java (TCP 25565) mỗi 30 giây, hỏng 6 lần liên tiếp mới buộc dừng; **buộc dừng không lưu world** nên có thể mất vài phút dữ liệu gần nhất (Paper tự lưu định kỳ).
- Khi Windows khởi động lại hoặc mất điện, `CrossplayHost.exe` bị tắt đột ngột: không lưu world kịp. Hãy bật sao lưu tự động.
- playit/UPnP: IP công cộng hoặc router có thể đổi sau khi mất điện; địa chỉ playit thường giữ nguyên.
- Chưa có thông báo (email/điện thoại) khi server sập; chỉ thấy trong giao diện và log.
- Đã kiểm tra tự động trên Linux (giết Java → tự mở lại; sập 6 lần → dừng; Tắt huỷ lần chờ; Thoát sạch tiến trình). **Chưa kiểm tra** phần Windows: chống ngủ, chạy khi đăng nhập, ẩn cửa sổ đen.

## Plugin
- Plugin lấy từ Modrinth (loader Paper/Spigot/Bukkit). App ưu tiên bản ghi rõ hỗ trợ phiên bản server, nếu không có thì lấy bản mới nhất và báo người dùng.
- Đã thử: EssentialsX 2.22.0 bật được trên Paper 26.3 nhưng báo "unsupported server version". WorldGuard + WorldEdit tự cài đúng phụ thuộc.
- Plugin có menu dạng rương hoặc giao diện riêng có thể hiển thị khác trên Bedrock. Plugin chat voice (Simple Voice Chat) không dùng được cho Bedrock.
- Đổi plugin cần khởi động lại server. App có nút ↻ Khởi động lại.

## iPhone / iOS
- Không có app iOS riêng. Bản build iOS cần máy Mac + tài khoản Apple Developer, và iOS không cho chạy server.
- Điều khiển server dùng Safari / "Thêm vào MH chính" (PWA). JS giữ ở chuẩn ES2018 để chạy trên Safari iOS 12 (iPhone 6). **Chưa thử trên iPhone thật.**
- Nút "Thêm vào Minecraft" trên iPhone dùng link `minecraft://?addExternalServer=…`. Chưa kiểm tra Minecraft iOS có xử lý link này giống Android không.

## Android
- v1 (điều khiển từ xa) chỉ dùng được trong cùng Wi-Fi, qua HTTP có mã PIN.
- v2 (server trên điện thoại):
  - Thử nghiệm, chỉ hỗ trợ ARM64, chỉ cùng mạng. Chưa có playit.
  - Cần Release `jre25-android`, được tạo bằng workflow `jre-android.yml`.
  - Chưa thử trên máy thật.
- targetSdk 28: Android 14+ cảnh báo "ứng dụng cũ" khi cài và không lên được Google Play. Đây là đánh đổi để chạy được Java mà không cần viết launcher C bằng NDK (ANDROID-FEASIBILITY §8).
- Xem thêm docs/ANDROID-FEASIBILITY.md.
