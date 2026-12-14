package server

import (
	"compress/gzip"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// The live stream is the panel's steadiest traffic: with a watchlist of
// fifteen and a chart open, about 6 MB an hour, most of it quotes repeating
// the same keys. Gzip over the whole stream, flushed after each event, sends
// about a seventh of that (0.9 MB an hour, measured on a two-minute
// recording; per-event gzip saved only a third). Each event still leaves at
// once: a sync flush ends it on a byte boundary the browser can inflate.
//
// A writer holds about 800 KB for as long as its stream is open, so at most
// TRADER_LIVE_GZIP_MAX streams (64 unless set) are compressed at once and
// the rest go as before: the service's memory ceiling, not the CPU, is what
// the number guards. TRADER_LIVE_GZIP=0 turns it off, should a proxy on the
// way start holding the compressed stream back.

const liveGzipDefault = 64

// liveGzip is the server's share of compressed streams.
type liveGzip struct {
	on    bool
	slots chan struct{}
}

func newLiveGzip() liveGzip {
	return liveGzip{on: os.Getenv("TRADER_LIVE_GZIP") != "0", slots: make(chan struct{}, liveGzipMax(os.Getenv("TRADER_LIVE_GZIP_MAX")))}
}

// liveGzipMax reads TRADER_LIVE_GZIP_MAX. 0 compresses nothing, like
// TRADER_LIVE_GZIP=0; anything that is not a whole number from 0 up keeps
// the default, and says so rather than guessing what was meant.
func liveGzipMax(v string) int {
	if v == "" {
		return liveGzipDefault
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		log.Printf("live: TRADER_LIVE_GZIP_MAX=%q is not a count; compressing up to %d streams", v, liveGzipDefault)
		return liveGzipDefault
	}
	return n
}

// liveOut is where one stream's events go: straight to the response, or
// through gzip.
type liveOut struct {
	w       io.Writer
	gz      *gzip.Writer
	flusher http.Flusher
	release func()
}

// liveOutput chooses for r's stream, and must be called before the headers
// are written: compressing sets Content-Encoding.
func (s *Server) liveOutput(w http.ResponseWriter, r *http.Request, flusher http.Flusher) *liveOut {
	out := &liveOut{w: w, flusher: flusher}
	if !s.liveGzip.on || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		return out
	}
	select {
	case s.liveGzip.slots <- struct{}{}:
	default:
		return out // every slot taken: this one goes plain
	}
	gz, err := gzip.NewWriterLevel(w, gzip.DefaultCompression)
	if err != nil {
		<-s.liveGzip.slots
		return out
	}
	w.Header().Set("Content-Encoding", "gzip")
	out.w, out.gz = gz, gz
	out.release = func() { <-s.liveGzip.slots }
	return out
}

// livePing keeps a quiet stream open: a comment, which the page ignores.
var livePing = []byte(": ping\n\n")

// write sends a piece of the stream and pushes it out at once. b may be
// shared with other streams (live.Event.Frame): it is only read.
func (o *liveOut) write(b []byte) error {
	if _, err := o.w.Write(b); err != nil {
		return err
	}
	if o.gz != nil {
		if err := o.gz.Flush(); err != nil {
			return err
		}
	}
	o.flusher.Flush()
	return nil
}

// close ends the stream's gzip, if any, and gives back its slot.
func (o *liveOut) close() {
	if o.gz == nil {
		return
	}
	o.gz.Close()
	o.flusher.Flush()
	o.release()
}
