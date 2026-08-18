package server

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// assetHandler serves the embedded panel.
//
// http.FileServer is not enough here: files inside an embed.FS have a zero
// modification time, so it sends no Last-Modified, no ETag and no Cache-Control
// at all. With none of those a browser is free to cache heuristically, and it
// will happily keep serving a stale app.js after a rebuild — which looks exactly
// like a fix that did not work. Hashing the contents once at startup gives every
// asset a strong ETag, and "no-cache" makes the browser revalidate rather than
// guess. Unchanged files still cost only a 304.
type assetHandler struct {
	fsys  fs.FS
	etags map[string]string
}

func newAssetHandler(fsys fs.FS) *assetHandler {
	h := &assetHandler{fsys: fsys, etags: map[string]string{}}
	fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		f, err := fsys.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		sum := sha256.New()
		if _, err := io.Copy(sum, f); err != nil {
			return nil
		}
		h.etags[p] = `"` + hex.EncodeToString(sum.Sum(nil)[:12]) + `"`
		return nil
	})
	return h
}

func (h *assetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" || name == "." {
		name = "index.html"
	}

	f, err := h.fsys.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		http.Error(w, "varlık okunamadı", http.StatusInternalServerError)
		return
	}

	if tag := h.etags[name]; tag != "" {
		w.Header().Set("ETag", tag)
		if match := r.Header.Get("If-None-Match"); match != "" && strings.Contains(match, tag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	// A zero modtime tells ServeContent to skip Last-Modified entirely, which is
	// what we want: the ETag is the authority.
	http.ServeContent(w, r, name, time.Time{}, rs)
}
