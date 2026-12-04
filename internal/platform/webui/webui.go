// Package webui serves the Flutter web client on the API origin (ADR 0009):
// no CORS, cookies work as ADR 0007 designed them, one artifact to deploy.
// The release build is embedded from dist/ (filled by `make web`); a binary
// built without it serves a short page saying so.
package webui

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
)

//go:embed all:dist
var embedded embed.FS

// csp allows only our own origin. CanvasKit needs 'wasm-unsafe-eval'; the
// Flutter engine injects inline styles. The build uses --csp, so no eval.
const csp = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; worker-src 'self' blob:; " +
	"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// hashed matches content-hashed file names (flutter build web --web-content-hash).
var hashed = regexp.MustCompile(`\.[0-9a-f]{8,}\.[a-z0-9]+$`)

// missing is served when the binary was built without the web client.
const missing = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>GoOps</title></head>
<body style="font-family:system-ui,sans-serif;max-width:40rem;margin:4rem auto;padding:0 1rem;line-height:1.5">
<h1 style="font-size:1.25rem">GoOps web client not included</h1>
<p>This goops-server binary was built without the web client. The API is available under <code>/api/v1</code>.
Build it with <code>make web</code> before <code>make build</code>, or set <code>GOOPS_WEB_DIR</code> to a <code>flutter build web</code> output.</p>
</body></html>`

type file struct {
	body []byte
	etag string
}

// Handler serves the client. dir, when set (GOOPS_WEB_DIR, development),
// serves a directory from disk on every request instead of the embedded build.
type Handler struct {
	files map[string]file // embedded build, read once
	dir   fs.FS
}

// New returns the handler for the embedded build, or for dir when not empty.
func New(dir string) (*Handler, error) {
	if dir != "" {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return nil, errors.New("GOOPS_WEB_DIR is not a directory")
		}
		return &Handler{dir: os.DirFS(dir)}, nil
	}
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil, err
	}
	return fromFS(sub)
}

// fromFS reads a build into memory with an ETag per file.
func fromFS(sub fs.FS) (*Handler, error) {
	files := map[string]file{}
	err := fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return err
		}
		b, err := fs.ReadFile(sub, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		files[p] = file{body: b, etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &Handler{files: files}, nil
}

// Included reports whether a web client is available.
func (h *Handler) Included() bool {
	_, ok := h.lookup("index.html")
	return ok
}

func (h *Handler) lookup(name string) (file, bool) {
	if h.dir == nil {
		f, ok := h.files[name]
		return f, ok
	}
	b, err := fs.ReadFile(h.dir, name)
	if err != nil {
		return file{}, false
	}
	return file{body: b}, true
}

// ServeHTTP serves files, and index.html for paths without an extension so
// that deep links (/devices/<id>) reach the client router.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	hd := w.Header()
	hd.Set("Content-Security-Policy", csp)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("Cross-Origin-Opener-Policy", "same-origin")

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	f, ok := h.lookup(name)
	if !ok && path.Ext(name) == "" {
		name = "index.html"
		f, ok = h.lookup(name)
	}
	if !ok {
		if name == "index.html" {
			hd.Set("Cache-Control", "no-store")
			hd.Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, missing)
			return
		}
		http.NotFound(w, r)
		return
	}
	switch {
	case h.dir != nil:
		hd.Set("Cache-Control", "no-store")
	case hashed.MatchString(name):
		hd.Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		// index.html, flutter_bootstrap.js and canvaskit/ keep their names
		// across deploys: revalidate with the ETag.
		hd.Set("Cache-Control", "no-cache")
	}
	if f.etag != "" {
		hd.Set("ETag", f.etag)
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(f.body))
}
