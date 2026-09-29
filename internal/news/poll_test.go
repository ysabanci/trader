package news

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"trader/internal/store"
)

// feedServer answers every path with a one-item feed, and records the highest
// number of requests it ever had open at once.
func feedServer(t *testing.T, hold time.Duration) (*httptest.Server, *int64) {
	t.Helper()
	var inFlight, peak int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt64(&inFlight, 1)
		for {
			old := atomic.LoadInt64(&peak)
			if cur <= old || atomic.CompareAndSwapInt64(&peak, old, cur) {
				break
			}
		}
		time.Sleep(hold) // long enough that the requests genuinely overlap
		atomic.AddInt64(&inFlight, -1)
		w.Header().Set("Content-Type", "application/xml")
		io.WriteString(w, `<rss><channel><item>`+
			`<title>başlık `+r.URL.Path+`</title>`+
			`<link>https://example.org`+r.URL.Path+`</link>`+
			`</item></channel></rss>`)
	}))
	t.Cleanup(srv.Close)
	return srv, &peak
}

func collectorOver(t *testing.T, urls []Source) *Collector {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "news.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c := New(st)
	// The seam the collector leaves for exactly this: poll a fixed list instead
	// of whatever the accounts have configured.
	c.Feeds = func() ([]Source, error) { return urls, nil }
	// The feed server is an httptest listener on 127.0.0.1, which the
	// production client refuses by design (guard.go).
	c.hc = &http.Client{Timeout: 20 * time.Second}
	return c
}

// TestPollFetchesConcurrentlyButBounded is the guard on the reason the cap
// exists: the source list is meant to grow from the panel, and without a limit
// a long one becomes a burst of simultaneous downloads every cycle.
func TestPollFetchesConcurrentlyButBounded(t *testing.T) {
	srv, peak := feedServer(t, 25*time.Millisecond)

	srcs := make([]Source, 40)
	for i := range srcs {
		srcs[i] = Source{
			Name:     fmt.Sprintf("Kaynak %d", i),
			URL:      fmt.Sprintf("%s/f%d", srv.URL, i),
			Category: "makro", Tier: TierWire, Enabled: true,
		}
	}
	c := collectorOver(t, srcs)

	if added := c.Poll(context.Background()); added != len(srcs) {
		t.Fatalf("%d başlık bekleniyordu, %d eklendi", len(srcs), added)
	}
	got := atomic.LoadInt64(peak)
	if got > pollConcurrency {
		t.Fatalf("eş zamanlılık sınırı aşıldı: aynı anda %d istek (sınır %d)", got, pollConcurrency)
	}
	// Bounded is the point, but serial would be a different bug.
	if got < 2 {
		t.Fatalf("hiç paralellik yok: tepe %d", got)
	}
}

// TestPollSkipsDisabledSources keeps the cap from quietly changing which feeds
// are read.
func TestPollSkipsDisabledSources(t *testing.T) {
	srv, _ := feedServer(t, 0)
	c := collectorOver(t, []Source{
		{Name: "Açık", URL: srv.URL + "/a", Category: "makro", Tier: TierWire, Enabled: true},
		{Name: "Kapalı", URL: srv.URL + "/b", Category: "makro", Tier: TierWire, Enabled: false},
	})
	if added := c.Poll(context.Background()); added != 1 {
		t.Fatalf("yalnız açık kaynak çekilmeliydi, %d başlık eklendi", added)
	}
}

// TestPollReturnsWhenTheContextIsCancelled proves every goroutine still
// reports: a queued fetch that is cancelled must not leave the collector
// waiting for a result that never arrives.
func TestPollReturnsWhenTheContextIsCancelled(t *testing.T) {
	srv, _ := feedServer(t, 50*time.Millisecond)

	srcs := make([]Source, 30)
	for i := range srcs {
		srcs[i] = Source{
			Name:     fmt.Sprintf("Kaynak %d", i),
			URL:      fmt.Sprintf("%s/f%d", srv.URL, i),
			Category: "makro", Tier: TierWire, Enabled: true,
		}
	}
	c := collectorOver(t, srcs)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already dead before the first fetch is even queued

	done := make(chan struct{})
	go func() { c.Poll(ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Poll iptal edilmiş bağlamda geri dönmedi — bir goroutine sonuç göndermemiş")
	}
}
