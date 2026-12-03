package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// TestAssetsGoOutCompressedOnce: a client that takes gzip gets the bytes
// compressed at startup (once, through the compressing middleware too, not
// twice); one that does not gets the file; the tag tells the two apart and a
// repeat visit is a 304.
func TestAssetsGoOutCompressedOnce(t *testing.T) {
	js := strings.Repeat("export const x = 'bir satır kod';\n", 200)
	h := newAssetHandler(fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<html><head></head><body></body></html>`)},
		"app.js":     &fstest.MapFile{Data: []byte(js)},
		"tiny.js":    &fstest.MapFile{Data: []byte("1")},
	})
	srv := compress(h)
	get := func(path, enc, match string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if enc != "" {
			r.Header.Set("Accept-Encoding", enc)
		}
		if match != "" {
			r.Header.Set("If-None-Match", match)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w
	}

	w := get("/app.js", "gzip, br", "")
	if w.Header().Get("Content-Encoding") != "gzip" || !strings.HasPrefix(w.Header().Get("ETag"), "W/") || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("başlıklar: %v", w.Header())
	}
	zr, err := gzip.NewReader(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(zr)
	if string(body) != js {
		t.Fatal("açılan gövde dosya değil (çift sıkıştırma?)")
	}
	if w.Body.Len() >= len(js)/5 {
		t.Fatalf("sıkışmadı: %d / %d", w.Body.Len(), len(js))
	}
	if again := get("/app.js", "gzip", w.Header().Get("ETag")); again.Code != http.StatusNotModified {
		t.Fatalf("tekrar ziyaret %d", again.Code)
	}

	plain := get("/app.js", "", "")
	if plain.Header().Get("Content-Encoding") != "" || plain.Body.String() != js || strings.HasPrefix(plain.Header().Get("ETag"), "W/") {
		t.Fatalf("gzip istemeyen: %v", plain.Header())
	}
	if tiny := get("/tiny.js", "gzip", ""); tiny.Header().Get("Content-Encoding") != "" || tiny.Body.String() != "1" {
		t.Fatalf("küçük dosya sıkıştırıldı: %v", tiny.Header())
	}
}
