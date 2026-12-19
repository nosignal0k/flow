package webui

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// NewHandler serves an embedded SPA filesystem with index.html fallback for client-side routes.
// When staticFS is nil (e.g., backend-only build without -tags embed_web), it returns a clean nil-safe fallback handler.
func NewHandler(staticFS fs.FS) http.Handler {
	if staticFS == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `<!doctype html><html><head><meta charset="utf-8"><title>flow</title></head><body><h1>flow backend running</h1><p>Frontend SPA assets are not embedded in this build. API docs: <a href="/api/docs">/api/docs</a></p></body></html>`)
		})
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		if f, err := staticFS.Open(cleanPath); err == nil {
			info, statErr := f.Stat()
			if statErr == nil && !info.IsDir() {
				defer f.Close()
				serveFile(w, r, cleanPath, f, info)
				return
			}
			_ = f.Close()
		}

		// SPA fallback to index.html for non-file routes (do not swallow missing asset files with extensions)
		if strings.Contains(path.Base(cleanPath), ".") && cleanPath != "index.html" {
			http.NotFound(w, r)
			return
		}

		idx, err := staticFS.Open("index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer idx.Close()
		info, err := idx.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		serveFile(w, r, "index.html", idx, info)
	})
}

func serveFile(w http.ResponseWriter, r *http.Request, name string, f fs.File, info fs.FileInfo) {
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else if name == "index.html" {
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	}
	if rs, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(w, r, name, info.ModTime(), rs)
		return
	}
	data, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "read asset failed", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(data)
}
