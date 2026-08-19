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
	delay time.Duration        // stands in for a slow provider
}

func (f *fakeProvider) Name() string         { return "fake" }
func (f *fakeProvider) Supports(string) bool { return true }
func (f *fakeProvider) Intervals() []market.Interval {
	return []market.Interval{market.Day1, market.Hour1}
}

func (f *fakeProvider) Candles(_ context.Context, _ string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	f.mu.Lock()
	f.asked = append(f.asked, store.Span{Start: start, End: end})
	fail, omit, delay := f.fail, f.omit, f.delay
	f.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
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

// TestFormingBarIsRefreshed guards that the unfinished bar never freezes: it
// is not marked covered, so it keeps being re-downloaded. Two things changed
// around it. The rate: it used to refresh on literally the next call, which
// put a provider round trip in front of every request; now it refreshes once
// the window has passed. And the timing: the download no longer happens while
// the caller waits, so the test has to let it land. The guarantee the test
// exists for, that the tail is never served stale forever, is unchanged.
func TestFormingBarIsRefreshed(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)
	clock := time.Now().UTC()
	f.now = func() time.Time { return clock }
	f.TailFresh = 5 * time.Second

	f.Candles(context.Background(), "SYM", market.Day1, clock.Add(-72*time.Hour), clock)
	f.tailWG.Wait()
	before := len(fp.windows())

	clock = clock.Add(6 * time.Second)
	f.Candles(context.Background(), "SYM", market.Day1, clock.Add(-72*time.Hour), clock)
	f.tailWG.Wait()
	if got := len(fp.windows()); got <= before {
		t.Fatal("oluşmakta olan bar pencere dolduktan sonra yeniden çekilmeliydi")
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

/* ── the forming bar ─────────────────────────────────────────────────── */

// midBar is a window end that lands inside an unfinished daily bar, which is
// what every request the panel makes looks like: it asks for the last N days,
// ending now.
func midBar() time.Time { return at(5).Add(6 * time.Hour) }

// TestFormingBarIsNotRedownloadedOnEveryRequest covers the reason the
// freshness window exists. The bar still forming is deliberately never marked
// covered, so it comes back as missing on every request; without the window
// each repeat pays a full provider round trip to re-download that one bar
// while the whole history is already in SQLite.
func TestFormingBarIsNotRedownloadedOnEveryRequest(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)
	clock := midBar()
	f.now = func() time.Time { return clock }
	f.TailFresh = 5 * time.Second

	if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), clock); err != nil {
		t.Fatal(err)
	}
	f.tailWG.Wait()
	first := len(fp.windows())

	for i := 0; i < 3; i++ {
		clock = clock.Add(time.Second)
		if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), clock); err != nil {
			t.Fatal(err)
		}
	}
	f.tailWG.Wait()
	if got := len(fp.windows()); got != first {
		t.Fatalf("oluşmakta olan bar tekrar indirilmiş: %d fazladan istek", got-first)
	}
}

// TestTheFormingBarIsFetchedOffTheRequestPath is the point of the whole
// arrangement: a slow provider must not slow the answer down. The cache holds
// the history, so the caller gets it now and the refresh happens behind them.
func TestTheFormingBarIsFetchedOffTheRequestPath(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)
	clock := midBar()
	f.now = func() time.Time { return clock }
	f.TailFresh = 5 * time.Second

	// Warm the cache while the provider is still quick.
	if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), clock); err != nil {
		t.Fatal(err)
	}
	f.tailWG.Wait()

	// Now make the provider slow and let the window lapse.
	fp.mu.Lock()
	fp.delay = 2 * time.Second
	fp.mu.Unlock()
	clock = clock.Add(time.Minute)

	started := time.Now()
	cs, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), clock)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatal(err)
	}
	if elapsed > time.Second {
		t.Fatalf("çağrı sağlayıcıyı beklemiş: %v", elapsed)
	}
	if len(cs) == 0 {
		t.Fatal("önbellekteki barlar hemen dönmeliydi")
	}
	f.tailWG.Wait() // let the background refresh finish before the store closes
}

// TestABackgroundRefreshDoesNotBlockTheNextRequest is a regression guard, and
// it caught a real one: holding the series lock across the background download
// handed the wait straight back to the reader, so the request that followed a
// refresh paid the provider round trip the refresh was meant to absorb. It
// measured as ~10 ms then ~295 ms, in that order.
func TestABackgroundRefreshDoesNotBlockTheNextRequest(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)
	clock := midBar()
	f.now = func() time.Time { return clock }
	f.TailFresh = 5 * time.Second

	if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), clock); err != nil {
		t.Fatal(err)
	}
	f.tailWG.Wait()

	fp.mu.Lock()
	fp.delay = 2 * time.Second
	fp.mu.Unlock()
	clock = clock.Add(time.Minute)

	// Kicks off a slow refresh behind the answer.
	if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), clock); err != nil {
		t.Fatal(err)
	}

	// While that refresh is still in flight, the next request must not queue
	// behind it.
	started := time.Now()
	if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), clock); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("arka plan tazelemesi sıradaki isteği bloklamış: %v", elapsed)
	}
	f.tailWG.Wait()
}

// TestHistoryIsNeverSuppressedByTheFreshnessWindow keeps the optimisation
// honest: only the trailing unfinished bar may be held back. A stretch nobody
// has downloaded must be fetched however recently the tail was refreshed, or
// the cache would quietly serve a series with a hole in it.
func TestHistoryIsNeverSuppressedByTheFreshnessWindow(t *testing.T) {
	fp := &fakeProvider{}
	f, _ := newFeed(t, fp)
	clock := midBar()
	f.now = func() time.Time { return clock }
	f.TailFresh = time.Hour // long enough that any suppression would show

	if _, err := f.Candles(context.Background(), "SYM", market.Day1, at(3), clock); err != nil {
		t.Fatal(err)
	}
	f.tailWG.Wait()
	before := len(fp.windows())

	cs, err := f.Candles(context.Background(), "SYM", market.Day1, at(0), at(3))
	if err != nil {
		t.Fatal(err)
	}
	f.tailWG.Wait()
	if got := len(fp.windows()); got == before {
		t.Fatal("hiç indirilmemiş geçmiş, tazelik penceresi yüzünden atlanmış")
	}
	if len(cs) != 3 {
		t.Fatalf("3 bar bekleniyordu, %d geldi", len(cs))
	}
}

func TestTailWindowNeverExceedsOneBar(t *testing.T) {
	f := &Feed{TailFresh: time.Minute}
	// A one-second chart must not have a new bar held back by a minute.
	if got := f.tailWindow(market.Sec1); got != time.Second {
		t.Fatalf("bir bardan uzun tutulmamalı, %v geldi", got)
	}
	// When the bar is longer than the setting, the setting stands.
	if got := f.tailWindow(market.Day1); got != time.Minute {
		t.Fatalf("ayar korunmalıydı, %v geldi", got)
	}
	if got := (&Feed{}).tailWindow(market.Day1); got != defaultTailFresh {
		t.Fatalf("varsayılan bekleniyordu, %v geldi", got)
	}
}
