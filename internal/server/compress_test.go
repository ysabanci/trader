package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func gzipGet(t *testing.T, h http.Handler, path string, accept bool) *http.Response {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if accept {
		req.Header.Set("Accept-Encoding", "gzip")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result()
}

func TestCompressLargeJSON(t *testing.T) {
	body := strings.Repeat(`{"time":"2026-08-18T00:00:00Z","open":64000.5,"close":64100.25},`, 400)
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, body)
	}))

	resp := gzipGet(t, h, "/api/candles", true)
	if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, gzip bekleniyordu", got)
	}
	if resp.Header.Get("Content-Length") != "" {
		t.Fatal("sıkıştırılmış yanıtta eski Content-Length kaldı")
	}
	raw, _ := io.ReadAll(resp.Body)
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("gzip akışı okunamadı: %v", err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("gzip çözülemedi: %v", err)
	}
	if string(out) != body {
		t.Fatal("açılan içerik özgün gövdeyle aynı değil")
	}
	if len(raw) >= len(body)/2 {
		t.Fatalf("sıkıştırma beklenen kazancı vermedi: %d -> %d", len(body), len(raw))
	}
}

func TestNoCompressWithoutAcceptEncoding(t *testing.T) {
	body := strings.Repeat("x", 50_000)
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, body)
	}))
	resp := gzipGet(t, h, "/api/x", false)
	if resp.Header.Get("Content-Encoding") != "" {
		t.Fatal("istemci gzip istemediği hâlde sıkıştırıldı")
	}
	out, _ := io.ReadAll(resp.Body)
	if string(out) != body {
		t.Fatal("gövde bozuldu")
	}
}

func TestSmallResponseNotCompressed(t *testing.T) {
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true}`)
	}))
	resp := gzipGet(t, h, "/api/health", true)
	if resp.Header.Get("Content-Encoding") == "gzip" {
		t.Fatal("küçük yanıt boşuna sıkıştırıldı")
	}
	out, _ := io.ReadAll(resp.Body)
	if string(out) != `{"ok":true}` {
		t.Fatalf("gövde bozuldu: %q", out)
	}
}

// TestEventStreamNotCompressed is the one that would break the terminal: gzip
// holds bytes back waiting for more input, so a compressed event stream would
// look frozen no matter how much data the collectors produced.
func TestEventStreamNotCompressed(t *testing.T) {
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		for i := 0; i < 3; i++ {
			io.WriteString(w, "data: {\"type\":\"quote\"}\n\n")
			w.(http.Flusher).Flush()
		}
	}))

	resp := gzipGet(t, h, "/api/live", true)
	if resp.Header.Get("Content-Encoding") == "gzip" {
		t.Fatal("olay akışı sıkıştırıldı; panel donmuş görünürdü")
	}
	out, _ := io.ReadAll(resp.Body)
	if n := strings.Count(string(out), "data: "); n != 3 {
		t.Fatalf("3 olay bekleniyordu, %d bulundu", n)
	}
}

// TestFlushBeforeThresholdPassesThrough covers a stream that flushes before it
// has produced enough bytes to judge: it must go out immediately rather than
// sitting in the buffer.
func TestFlushBeforeThresholdPassesThrough(t *testing.T) {
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, "kisa")
		w.(http.Flusher).Flush()
	}))
	resp := gzipGet(t, h, "/api/stream", true)
	out, _ := io.ReadAll(resp.Body)
	if string(out) != "kisa" {
		t.Fatalf("gövde bozuldu: %q", out)
	}
	if resp.Header.Get("Content-Encoding") == "gzip" {
		t.Fatal("flush edilen kısa gövde sıkıştırıldı")
	}
}

func TestAlreadyCompressedTypesSkipped(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{7}, 40_000)...)
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	}))
	resp := gzipGet(t, h, "/api/snapshots/1/image", true)
	if resp.Header.Get("Content-Encoding") == "gzip" {
		t.Fatal("PNG yeniden sıkıştırıldı")
	}
	out, _ := io.ReadAll(resp.Body)
	if !bytes.Equal(out, png) {
		t.Fatal("görüntü bozuldu")
	}
}

func TestStatusCodePreserved(t *testing.T) {
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		io.WriteString(w, strings.Repeat(`{"error":"sağlayıcı yanıt vermedi"},`, 200))
	}))
	resp := gzipGet(t, h, "/api/candles", true)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("durum kodu %d, 502 bekleniyordu", resp.StatusCode)
	}
	if resp.Header.Get("Content-Encoding") != "gzip" {
		t.Fatal("hata gövdesi sıkıştırılmadı")
	}
}

func TestEmptyBodyStatusPreserved(t *testing.T) {
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	resp := gzipGet(t, h, "/api/drawings", true)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("durum kodu %d, 204 bekleniyordu", resp.StatusCode)
	}
}

func TestVaryHeaderSet(t *testing.T) {
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "x")
	}))
	resp := gzipGet(t, h, "/", true)
	if !strings.Contains(resp.Header.Get("Vary"), "Accept-Encoding") {
		t.Fatal("Vary: Accept-Encoding eksik; önbellekler iki kodlamayı karıştırır")
	}
}

// TestSlowStreamNotHeldBack is a timing guard: an event stream that produces one
// message a second must not be buffered until it grows past the size threshold.
func TestSlowStreamNotHeldBack(t *testing.T) {
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: ilk\n\n")
		w.(http.Flusher).Flush()
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/live", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()

	done := make(chan struct{})
	go func() { h.ServeHTTP(rec, req); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("akış işleyicisi takıldı")
	}
	if !strings.Contains(rec.Body.String(), "data: ilk") {
		t.Fatalf("ilk olay geçmedi: %q", rec.Body.String())
	}
}
