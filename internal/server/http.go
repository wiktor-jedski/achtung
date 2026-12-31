package server

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(coding, "gzip") {
			continue
		}
		if weight, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			q, err := strconv.ParseFloat(weight, 64)
			return err == nil && q > 0 && q <= 1
		}
		return true
	}
	return false
}

// Handler exposes game routes only. Embedded clients do not need an SPA catch-all.
func (s *Server) Handler(assets fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", s.socket)
	asset := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			file := name
			if file == "" {
				leaf := r.PathValue("name")
				if strings.Contains(leaf, "/") || strings.HasSuffix(leaf, ".gz") {
					http.NotFound(w, r)
					return
				}
				file = "assets/" + leaf
			}
			h := w.Header()
			h.Set("Vary", "Accept-Encoding")
			var data []byte
			var err error
			if acceptsGzip(r.Header.Get("Accept-Encoding")) {
				data, err = fs.ReadFile(assets, file+".gz")
				if err == nil {
					h.Set("Content-Encoding", "gzip")
				}
			}
			if data == nil {
				data, err = fs.ReadFile(assets, file)
			}
			if err != nil {
				http.NotFound(w, r)
				return
			}
			h.Set("Content-Type", mime.TypeByExtension(path.Ext(file)))
			h.Set("Content-Length", strconv.Itoa(len(data)))
			if name == "" {
				h.Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				h.Set("Cache-Control", "no-cache")
			}
			if r.Method != http.MethodHead {
				_, _ = w.Write(data)
			}
		}
	}
	for _, pattern := range []string{"GET /{$}", "GET /r/{code}", "GET /benchmark"} {
		mux.HandleFunc(pattern, asset("index.html"))
	}
	mux.HandleFunc("GET /licenses", asset("licenses.txt"))
	mux.HandleFunc("GET /assets/{name}", asset(""))
	mux.HandleFunc("GET /icon.svg", asset("icon.svg"))
	mux.HandleFunc("GET /trails.svg", asset("trails.svg"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		mux.ServeHTTP(w, r)
	})
}
