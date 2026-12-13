package server

import "strings"

// Diagnose đọc các dòng cuối của nhật ký và trả về lời giải thích tiếng Việt cho các lỗi khởi động hay gặp ("" nếu không nhận ra).
func Diagnose(lines []string) string {
	text := strings.Join(lines, "\n")
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(text, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("Unsupported Java detected"):
		return "Paper từ chối bản Java này vì không phải bản phát hành chính thức (tên phiên bản có chữ \"internal\"). Hãy cập nhật Crossplay Host lên bản mới nhất (bản mới tự bỏ qua kiểm tra này cho Java trên điện thoại)."
	case has("UnsupportedClassVersionError", "has been compiled by a more recent version of the Java Runtime"):
		return "Bản Java quá cũ so với server Minecraft này. Xoá thư mục CrossplayHost-data\\runtime để app tải lại Java mới."
	case has("Address already in use", "FAILED TO BIND TO PORT", "Failed to bind to port"):
		return "Cổng 25565 đang bị chương trình khác dùng (có thể là một server Minecraft khác đang mở). Hãy tắt nó rồi mở lại."
	case has("Could not reserve enough space", "Too small initial heap", "Invalid maximum heap size", "OutOfMemoryError"):
		return "Thiếu RAM: hãy chỉnh RAM cho server ở tab Cài đặt (đặt thấp hơn lượng RAM trống của máy), rồi mở lại."
	case has("Cannot run server in a directory with ! or +"):
		return "Đường dẫn thư mục chứa dấu ! hoặc +. Hãy chuyển Crossplay Host sang thư mục có tên đơn giản."
	case has("Mod resolution failed", "Incompatible mods found", "Could not execute entrypoint", "ModResolutionException"):
		return "Có mod không hợp với phiên bản này. Vào tab 🧱 Mod, gỡ mod vừa cài rồi mở lại."
	case has("Error loading plugin", "Could not load 'plugins", "Failed to load plugin"):
		return "Có plugin lỗi không nạp được. Vào tab 🧩 Plugin, gỡ plugin vừa cài rồi mở lại."
	case has("Loading a newer configuration than is supported"):
		return "File cấu hình do bản Minecraft mới hơn tạo ra. Bấm Mở server lại, app sẽ tự cất cấu hình cũ."
	}
	return ""
}
