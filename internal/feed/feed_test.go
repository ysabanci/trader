package feed

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"trader/internal/market"
	"trader/internal/store"
)

var base = time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)

func at(days int) time.Time { return base.AddDate(0, 0, days) }

// fakeProvider serves one daily bar per day in the requested window and records
// every window it was asked for, so tests can assert what was downloaded.
type fakeProvider struct {
	mu    sync.Mutex
	asked []store.Span
	fail  error
	omit  func(time.Time) bool // bars the "provider" has no data for
}

func (f *fakeProvider) Name() string         { return "fake" }
func (f *fakeProvider) Supports(string) bool { return true }
func (f *fakeProvider) Intervals() []market.Interval {
	return []market.Interval{market.Day1, market.Hour1}
}

func (f *fakeProvider) Candles(_ context.Context, _ string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	f.mu.Lock()
	f.asked = append(f.asked, store.Span{Start: start, End: end})
	fail, omit := f.fail, f.omit
	f.mu.Unlock()
	if fail != nil {
		return nil, fail
	}
	var out []market.Candle
	for t := start.Truncate(24 * time.Hour); t.Before(end); t = t.Add(24 * time.Hour) {
		if t.Before(start) || (omit != nil && omit(t)) {
			continue
		}
		out = append(out, market.Candle{Time: t, Open: 10, High: 11, Low: 9, Close: 10, Volume: 1})
	}
	return out, nil
}

func (f *fakeProvider) windows() []store.Span {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]store.Span(nil), f.asked...)
}

func newFeed(t *testing.T, p market.Provider) (*Feed, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "feed.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &Feed{Reg: market.NewRegistryWith(p), Store: st}, st
}

func TestFirstCallDownloadsWholeWindow(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)

	cs, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), at(5))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 5 {
		t.Fatalf("want 5 bars, got %d", len(cs))
	}
	if got := fp.windows(); len(got) != 1 {
		t.Fatalf("want one download, got %d", len(got))
	}
}

func TestSecondCallDownloadsNothingNew(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)

	// End in the past so the whole window is settled and can be marked covered.
	f.Candles(context.Background(), "SYM", market.Day1, at(0), at(5))
	before := len(fp.windows())
	cs, err := f.Candles(context.Background(), "SYM", market.Day1, at(1), at(4))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 3 {
		t.Fatalf("want 3 cached bars, got %d", len(cs))
	}
	if got := fp.windows(); len(got) != before {
		t.Fatalf("a covered window must not be re-downloaded: %v", got)
	}
}

// The regression this whole mechanism exists for. Two separate windows leave a
// hole between them; knowing only the oldest and newest bar cannot tell that
// apart from a complete series, so the middle would never be fetched.
func TestHoleBetweenTwoWindowsIsFilled(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)

	if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), at(4)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(7), at(10)); err != nil {
		t.Fatal(err)
	}

	cs, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), at(10))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 10 {
		t.Fatalf("the middle must be filled in: want 10 bars, got %d", len(cs))
	}
	windows := fp.windows()
	gap := windows[len(windows)-1]
	if !gap.Start.Equal(at(4)) || !gap.End.Equal(at(7)) {
		t.Fatalf("only the hole should be downloaded, got %v..%v", gap.Start, gap.End)
	}
	if len(windows) != 3 {
		t.Fatalf("want exactly 3 downloads (two windows plus the hole), got %d", len(windows))
	}
}

func TestGapWithNoProviderDataIsNotRefetched(t *testing.T) {
	// A market that is simply closed on those days must be remembered as
	// "asked, nothing there" rather than retried on every request.
	fp := &fakeProvider{omit: func(t time.Time) bool {
		return !t.Before(at(4)) && t.Before(at(7))
	}}
	f, _ := newFeed(t, fp)

	f.Candles(context.Background(), "SYM", market.Day1, at(0), at(10))
	before := len(fp.windows())
	cs, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), at(10))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 7 {
		t.Fatalf("want the 7 bars that exist, got %d", len(cs))
	}
	if got := len(fp.windows()); got != before {
		t.Fatalf("an empty stretch must not be re-asked: %d extra calls", got-before)
	}
}

func TestFormingBarIsRefreshed(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)
	now := time.Now().UTC()

	f.Candles(context.Background(), "SYM", market.Day1, now.Add(-72*time.Hour), now)
	before := len(fp.windows())
	f.Candles(context.Background(), "SYM", market.Day1, now.Add(-72*time.Hour), now)
	if got := len(fp.windows()); got <= before {
		t.Fatal("the bar still forming must be re-fetched on the next call")
	}
}

func TestDownloadFailureServesCache(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)
	f.Candles(context.Background(), "SYM", market.Day1, at(0), at(5))

	fp.mu.Lock()
	fp.fail = errors.New("ağ yok")
	fp.mu.Unlock()

	cs, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), at(8))
	if err != nil {
		t.Fatalf("cached bars should still be served: %v", err)
	}
	if len(cs) != 5 {
		t.Fatalf("want the 5 cached bars, got %d", len(cs))
	}
}

func TestDownloadFailureWithEmptyCacheErrors(t *testing.T) {
	fp := &fakeProvider{fail: errors.New("ağ yok")}
	f, _ := newFeed(t, fp)

	if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), at(5)); err == nil {
		t.Fatal("with nothing cached the failure must surface")
	}
}

func TestFailedWindowIsNotMarkedCovered(t *testing.T) {
	fp := &fakeProvider{fail: errors.New("ağ yok")}
	f, st := newFeed(t, fp)
	f.Candles(context.Background(), "SYM", market.Day1, at(0), at(5))

	missing, err := st.Missing("fake", "SYM", market.Day1, at(0), at(5))
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 {
		t.Fatalf("a failed download must leave the window missing, got %v", missing)
	}
}

func TestRejectsBadArguments(t *testing.T) {
	f, _ := newFeed(t, &fakeProvider{})
	if _, err := f.Candles(context.Background(), "SYM", "13x", at(0), at(5)); err == nil {
		t.Fatal("an unknown interval must be rejected")
	}
	if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(5), at(0)); err == nil {
		t.Fatal("an inverted window must be rejected")
	}
	if _, err := f.Candles(context.Background(), "", market.Day1, at(0), at(5)); err == nil {
		t.Fatal("an empty symbol must be rejected")
	}
}

func TestConcurrentCallsDownloadOnce(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f.Candles(context.Background(), "SYM", market.Day1, at(0), at(5))
		}()
	}
	wg.Wait()
	if got := len(fp.windows()); got != 1 {
		t.Fatalf("the series lock should collapse concurrent callers into one download, got %d", got)
	}
}

func TestCanonical(t *testing.T) {
	f, _ := newFeed(t, &fakeProvider{})
	got, err := f.Canonical("SYM")
	if err != nil {
		t.Fatal(err)
	}
	if got != "fake:SYM" {
		t.Fatalf("want fake:SYM, got %q", got)
	}
}
