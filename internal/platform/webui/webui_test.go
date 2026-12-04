package webui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func build(t *testing.T) *Handler {
	t.Helper()
	h, err := fromFS(fstest.MapFS{
		"index.html":                 {Data: []byte("<!DOCTYPE html><title>GoOps</title>")},
		"flutter_bootstrap.js":       {Data: []byte("bootstrap")},
		"main.dart.0a1b2c3d4e5f.js":  {Data: []byte("main")},
		"canvaskit/canvaskit.wasm":   {Data: []byte("wasm")},
		".last_build_id":             {Data: []byte("x")},
		"assets/fonts/Inter-Regular": {Data: []byte("font")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(h http.Handler, method, path string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandler_ServesFilesAndDeepLinks(t *testing.T) {
	t.Parallel()
	h := build(t)
	tests := []struct {
		path, wantBody, wantCache string
		wantCode                  int
	}{
		{"/", "<!DOCTYPE html>", "no-cache", 200},
		{"/devices/7c0e", "<!DOCTYPE html>", "no-cache", 200}, // deep link: the client routes it
		{"/flutter_bootstrap.js", "bootstrap", "no-cache", 200},
		{"/main.dart.0a1b2c3d4e5f.js", "main", "public, max-age=31536000, immutable", 200},
		{"/canvaskit/canvaskit.wasm", "wasm", "no-cache", 200}, // not content-hashed
		{"/missing.js", "", "", 404},                           // a file name never falls back to index.html
		{"/.last_build_id", "", "", 404},                       // dot files are not served
		{"/../../etc/passwd", "<!DOCTYPE html>", "no-cache", 200},
	}
	for _, tc := range tests {
		rec := get(h, "GET", tc.path, nil)
		if rec.Code != tc.wantCode || !strings.HasPrefix(rec.Body.String(), tc.wantBody) {
			t.Errorf("GET %s = %d %q, want %d %q", tc.path, rec.Code, rec.Body.String(), tc.wantCode, tc.wantBody)
			continue
		}
		if tc.wantCode == 200 && rec.Header().Get("Cache-Control") != tc.wantCache {
			t.Errorf("GET %s Cache-Control = %q, want %q", tc.path, rec.Header().Get("Cache-Control"), tc.wantCache)
		}
	}
}

func TestHandler_SecurityHeadersAndMethods(t *testing.T) {
	t.Parallel()
	h := build(t)
	rec := get(h, "GET", "/", nil)
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "'wasm-unsafe-eval'", "frame-ancestors 'none'", "connect-src 'self'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("headers = %v", rec.Header())
	}
	if got := get(h, "POST", "/", nil); got.Code != http.StatusMethodNotAllowed || got.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST / = %d, Allow %q", got.Code, got.Header().Get("Allow"))
	}
	if got := get(h, "HEAD", "/", nil); got.Code != 200 || got.Body.Len() != 0 {
		t.Errorf("HEAD / = %d with %d body bytes", got.Code, got.Body.Len())
	}
}

func TestHandler_ETagRevalidation(t *testing.T) {
	t.Parallel()
	h := build(t)
	etag := get(h, "GET", "/flutter_bootstrap.js", nil).Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	if got := get(h, "GET", "/flutter_bootstrap.js", map[string]string{"If-None-Match": etag}); got.Code != http.StatusNotModified {
		t.Errorf("conditional GET = %d, want 304", got.Code)
	}
}

func TestHandler_WithoutBuild(t *testing.T) {
	t.Parallel()
	h, err := fromFS(fstest.MapFS{".keep": {Data: []byte("placeholder")}})
	if err != nil {
		t.Fatal(err)
	}
	if h.Included() {
		t.Error("Included() = true without index.html")
	}
	rec := get(h, "GET", "/devices", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "web client not included") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("GET /devices = %d %q", rec.Code, rec.Body.String())
	}
}

func TestNew_Dir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("dev build"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	rec := get(h, "GET", "/networks", nil)
	if rec.Body.String() != "dev build" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("GET /networks = %q, Cache-Control %q", rec.Body.String(), rec.Header().Get("Cache-Control"))
	}
	if _, err := New(filepath.Join(dir, "absent")); err == nil {
		t.Error("New(absent dir) = nil error")
	}
}

func TestNew_Embedded(t *testing.T) {
	t.Parallel()
	if _, err := New(""); err != nil {
		t.Fatal(err)
	}
}
