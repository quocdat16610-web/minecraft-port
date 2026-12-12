// Package web chứa giao diện (HTML/JS thuần, tiếng Việt) nhúng vào chương trình.
// JS giữ ở mức ES2018 để chạy được trên Safari iOS 12 (iPhone 6) và WebView Android cũ.
package web

import (
	"embed"
	"net/http"
)

//go:embed index.html manifest.webmanifest icon-180.png icon-512.png
var files embed.FS

var types = map[string]string{
	"/index.html":           "text/html; charset=utf-8",
	"/manifest.webmanifest": "application/manifest+json",
	"/icon-180.png":         "image/png",
	"/icon-512.png":         "image/png",
}

func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/" {
			p = "/index.html"
		}
		ct, ok := types[p]
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, _ := files.ReadFile(p[1:])
		w.Header().Set("Content-Type", ct)
		w.Write(b)
	})
}
