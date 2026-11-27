package controlplane

import (
	"embed"
	"net/http"
)

//go:embed ui/*
var adminUI embed.FS

func serveAdminUI(w http.ResponseWriter, path string) bool {
	var name, contentType string
	switch path {
	case "/admin", "/admin/":
		name, contentType = "index.html", "text/html; charset=utf-8"
	case "/admin/app.js":
		name, contentType = "app.js", "text/javascript; charset=utf-8"
	case "/admin/app.css":
		name, contentType = "app.css", "text/css; charset=utf-8"
	default:
		return false
	}
	body, err := adminUI.ReadFile("ui/" + name)
	if err != nil {
		http.NotFound(w, nil)
		return true
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_, _ = w.Write(body)
	return true
}
