package feed

import (
	"context"
	"sync"
	"testing"
	"time"

	"trader/internal/market"
)

// leftProvider holds its download until released, and notes whether the
// download's context was cancelled under it.
type leftProvider struct {
	fakeProvider
	started chan struct{}
	release chan struct{}
	once    sync.Once
	cut     bool
}

func (p *leftProvider) Candles(ctx context.Context, sym string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	p.once.Do(func() { close(p.started) })
	<-p.release
	if ctx.Err() != nil {
		p.mu.Lock()
		p.cut = true
		p.mu.Unlock()
		return nil, ctx.Err()
	}
	return p.fakeProvider.Candles(ctx, sym, iv, start, end)
}

// TestADownloadOutlivesTheReaderWhoLeft: a reader who stops waiting (the next
// pair clicked) does not cut the download off; it is kept, and the reader who
// comes back is answered from it without another download.
func TestADownloadOutlivesTheReaderWhoLeft(t *testing.T) {
	p := &leftProvider{started: make(chan struct{}), release: make(chan struct{})}
	f, _ := newFeed(t, p)

	ctx, leave := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.Candles(ctx, "SYM", market.Day1, at(0), at(5))
	}()
	<-p.started
	leave()
	close(p.release)
	<-done

	if p.cut {
		t.Fatal("okuyucu ayrılınca indirme kesildi")
	}
	cs, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), at(5))
	if err != nil || len(cs) != 5 {
		t.Fatalf("geri dönen okuyucu: %d bar, %v", len(cs), err)
	}
	if got := len(p.windows()); got != 1 {
		t.Fatalf("aynı boşluk %d kez indirildi", got)
	}
}
