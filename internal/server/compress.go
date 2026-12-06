package server

import (
	"compress/gzip"
	"net/http"
	"strings"
	"sync"
)

// gzipLevel is a deliberate middle setting. Measured on a megabyte of candle
// JSON: level 1 gives 5.6x, level 5 gives 7.5x, level 9 only 8.4x but costs
// four times the CPU of level 5. On the smallest Oracle instance — an eighth of
// a core — level 9 would spend more time compressing than it saves on the wire.
const gzipLevel = 5

// gzipMinSize is the point below which compressing is not worth it: a small
// response already fits in a single packet, and the gzip header would eat most
// of the saving anyway.
const gzipMinSize = 1400

var gzipPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(nil, gzipLevel)
		return w
	},
}

// compress gzips responses for clients that accept it.
//
// This matters far more once the panel is reached over a network than it does
// on loopback: a week of one-minute candles is a megabyte of JSON, which is free
// locally and a third of a second on a 25 Mbit link. Compressed it is 137 KB.
func compress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		// Caches and conditional requests must not mix the two encodings.
		w.Header().Add("Vary", "Accept-Encoding")

		gw := &gzipWriter{ResponseWriter: w, status: http.StatusOK}
		defer gw.Close()
		next.ServeHTTP(gw, r)
	})
}

// gzipWriter buffers the start of a response so it can decide whether
// compressing is worthwhile, then either passes the bytes through untouched or
// streams them through gzip.
type gzipWriter struct {
	http.ResponseWriter

	status  int
	buf     []byte
	gz      *gzip.Writer
	decided bool
	sent    bool // headers already written to the underlying writer
}

func (g *gzipWriter) WriteHeader(status int) {
	// Held back: the decision to compress changes the headers, and it cannot be
	// made until there is enough body to judge.
	g.status = status
}

func (g *gzipWriter) Write(p []byte) (int, error) {
	if g.decided {
		if g.gz != nil {
			return g.gz.Write(p)
		}
		return g.ResponseWriter.Write(p)
	}

	g.buf = append(g.buf, p...)
	if len(g.buf) < gzipMinSize {
		return len(p), nil // still too small to judge
	}
	if err := g.decide(true); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Flush passes streaming responses straight through. An event stream must never
// be buffered here: the whole point is that each event leaves immediately, and
// this gzip would hold bytes back waiting for more input. The live stream
// compresses itself, flushing after every event (livegzip.go).
func (g *gzipWriter) Flush() {
	if !g.decided {
		g.decide(false)
	}
	if g.gz != nil {
		g.gz.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// decide commits to compressing or not, writes the headers, and drains whatever
// was buffered. compressible is false when the caller already knows this is a
// stream that must not be held up.
func (g *gzipWriter) decide(compressible bool) error {
	g.decided = true

	// The size test belongs here as well as in Write: a response that ends
	// before reaching the threshold arrives at this point with a short buffer,
	// and compressing it would add a gzip header to save nothing.
	// A body that arrives already encoded (the assets, compressed once at
	// startup) passes as it is.
	if compressible && len(g.buf) >= gzipMinSize && g.ResponseWriter.Header().Get("Content-Encoding") == "" &&
		shouldCompress(g.ResponseWriter.Header().Get("Content-Type")) {
		h := g.ResponseWriter.Header()
		h.Set("Content-Encoding", "gzip")
		// The stored length describes the uncompressed body and is now wrong;
		// leaving it makes the client truncate the response.
		h.Del("Content-Length")
		// An ETag identifies the bytes on the wire, which are no longer the same.
		if tag := h.Get("ETag"); tag != "" && !strings.HasPrefix(tag, "W/") {
			h.Set("ETag", "W/"+tag)
		}
		g.gz = gzipPool.Get().(*gzip.Writer)
		g.gz.Reset(g.ResponseWriter)
	}

	g.sent = true
	g.ResponseWriter.WriteHeader(g.status)

	if len(g.buf) == 0 {
		return nil
	}
	var err error
	if g.gz != nil {
		_, err = g.gz.Write(g.buf)
	} else {
		_, err = g.ResponseWriter.Write(g.buf)
	}
	g.buf = nil
	return err
}

// Close finishes a response that never grew past the threshold.
func (g *gzipWriter) Close() {
	if !g.decided {
		g.decide(true)
	}
	if g.gz != nil {
		g.gz.Close()
		gzipPool.Put(g.gz)
		g.gz = nil
	}
	if !g.sent {
		g.ResponseWriter.WriteHeader(g.status)
	}
}

// shouldCompress reports whether a content type gains anything from gzip.
// Images and archives are already compressed, and an event stream must not be
// buffered at all.
func shouldCompress(contentType string) bool {
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch {
	case ct == "":
		return true // JSON handlers that let net/http sniff the type
	case ct == "text/event-stream":
		return false
	case strings.HasPrefix(ct, "image/"),
		strings.HasPrefix(ct, "video/"),
		strings.HasPrefix(ct, "audio/"),
		strings.HasPrefix(ct, "font/"):
		return false
	case ct == "application/zip", ct == "application/gzip", ct == "application/x-gzip":
		return false
	}
	return true
}
