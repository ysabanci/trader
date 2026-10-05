package market

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var base = time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)

func dayAt(days int) time.Time { return base.AddDate(0, 0, days) }

// TestYahooWidensShortIntradayWindows: Yahoo answers a one or two minute window
// with no bars although they exist (measured: period1 two minutes back gave 0
// bars, three minutes back gave 3). The feed tops a series up with exactly such
// windows and recorded the empty answer as covered, so the chart froze and the
// cache kept the hole. The request must be widened, and what comes back trimmed
// to the bar holding start.
func TestYahooWidensShortIntradayWindows(t *testing.T) {
	end := time.Date(2026, 10, 5, 12, 59, 38, 0, time.UTC)
	start := time.Date(2026, 10, 5, 12, 58, 0, 0, time.UTC)
	live := time.Date(2026, 10, 5, 12, 59, 30, 0, time.UTC)
	var p1 int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p1, _ = strconv.ParseInt(r.URL.Query().Get("period1"), 10, 64)
		var ts, px []string
		// Like Yahoo: nothing for a window this short, the bars otherwise.
		if end.Sub(time.Unix(p1, 0)) >= 3*time.Minute {
			for m := time.Unix(p1, 0).UTC().Truncate(time.Minute); m.Before(live); m = m.Add(time.Minute) {
				ts, px = append(ts, strconv.FormatInt(m.Unix(), 10)), append(px, "1.12")
			}
			ts, px = append(ts, strconv.FormatInt(live.Unix(), 10)), append(px, "1.13")
		}
		j := func(xs []string) string { return "[" + strings.Join(xs, ",") + "]" }
		fmt.Fprintf(w, `{"chart":{"result":[{"timestamp":%s,"indicators":{"quote":[{"open":%s,"high":%s,"low":%s,"close":%s,"volume":%s}]}}],"error":null}}`,
			j(ts), j(px), j(px), j(px), j(px), j(px))
	}))
	defer srv.Close()

	y := NewYahoo(srv.Client())
	y.base = srv.URL
	cs, err := y.Candles(context.Background(), "EURUSD=X", Min1, start, end)
	if err != nil {
		t.Fatal(err)
	}
	if got := end.Sub(time.Unix(p1, 0)); got < 30*time.Minute {
		t.Fatalf("Yahoo'ya %v'lık pencere gitti; bu kadar kısa pencere boş döner", got)
	}
	if len(cs) != 2 || !cs[0].Time.Equal(start) || !cs[1].Time.Equal(start.Add(time.Minute)) {
		t.Fatalf("12:58 ve oluşan 12:59 bekleniyordu, gelen: %v", times(cs))
	}
	if cs[1].Close != 1.13 {
		t.Fatalf("oluşan bar son okumayı taşımıyor: %v", cs[1].Close)
	}
}

func bar(t time.Time, close float64) Candle {
	return Candle{Time: t, Open: close, High: close, Low: close, Close: close, Volume: 1}
}

/* ── Clean ──────────────────────────────────────────────────────────── */

func TestCleanSortsAndDeduplicates(t *testing.T) {
	got := Clean([]Candle{bar(dayAt(3), 3), bar(dayAt(1), 1), bar(dayAt(3), 9), bar(dayAt(2), 2)}, dayAt(0), dayAt(5))
	if len(got) != 3 {
		t.Fatalf("want 3 unique bars, got %d", len(got))
	}
	for i := 1; i < len(got); i++ {
		if !got[i-1].Time.Before(got[i].Time) {
			t.Fatalf("bars must be ascending, got %v", got)
		}
	}
}

func TestCleanTrimsToHalfOpenWindow(t *testing.T) {
	got := Clean([]Candle{bar(dayAt(0), 1), bar(dayAt(1), 2), bar(dayAt(2), 3)}, dayAt(1), dayAt(2))
	if len(got) != 1 || !got[0].Time.Equal(dayAt(1)) {
		t.Fatalf("[1,2) must keep only bar 1, got %v", got)
	}
}

func TestCleanDropsNonPositiveCloses(t *testing.T) {
	got := Clean([]Candle{bar(dayAt(1), 0), bar(dayAt(2), -1), bar(dayAt(3), 5)}, dayAt(0), dayAt(5))
	if len(got) != 1 {
		t.Fatalf("want only the valid bar, got %v", got)
	}
}

/* ── intervals ──────────────────────────────────────────────────────── */

func TestIntervalValidity(t *testing.T) {
	if !Day1.Valid() || Interval("13x").Valid() {
		t.Fatal("interval validity is wrong")
	}
	if Day1.Duration() != 24*time.Hour {
		t.Fatalf("1d must be 24h, got %v", Day1.Duration())
	}
}

func TestIntervalsAreOrderedShortestFirst(t *testing.T) {
	ivs := Intervals()
	for i := 1; i < len(ivs); i++ {
		if ivs[i-1].Duration() >= ivs[i].Duration() {
			t.Fatalf("intervals must be ascending, got %v", ivs)
		}
	}
}

/* ── routing ────────────────────────────────────────────────────────── */

type stub struct {
	name    string
	claims  map[string]bool
	catches bool // claims everything
}

func (s *stub) Name() string { return s.name }
func (s *stub) Supports(sym string) bool {
	return s.catches || s.claims[sym]
}
func (s *stub) Intervals() []Interval { return []Interval{Day1} }
func (s *stub) Candles(context.Context, string, Interval, time.Time, time.Time) ([]Candle, error) {
	return nil, nil
}

func testRegistry() *Registry {
	return NewRegistryWith(
		&stub{name: "first", claims: map[string]bool{"MINE": true}},
		&stub{name: "last", catches: true},
	)
}

func TestResolveExplicitPrefix(t *testing.T) {
	p, sym, err := testRegistry().Resolve("last:ANYTHING")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "last" || sym != "ANYTHING" {
		t.Fatalf("got %s:%s", p.Name(), sym)
	}
}

func TestResolveBarePrefersTheClaimingProvider(t *testing.T) {
	p, _, err := testRegistry().Resolve("MINE")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "first" {
		t.Fatalf("want first, got %s", p.Name())
	}
}

func TestResolveBareFallsThroughToTheCatchAll(t *testing.T) {
	p, _, err := testRegistry().Resolve("SOMETHINGELSE")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name() != "last" {
		t.Fatalf("want last, got %s", p.Name())
	}
}

func TestResolveRejectsUnknownProviderAndEmpty(t *testing.T) {
	r := testRegistry()
	if _, _, err := r.Resolve("nope:X"); err == nil {
		t.Fatal("an unknown provider must be rejected")
	}
	if _, _, err := r.Resolve("   "); err == nil {
		t.Fatal("an empty symbol must be rejected")
	}
}

/* ── Binance ────────────────────────────────────────────────────────── */

const klinePage = `[[1714521600000,"1.0","2.0","0.5","1.5","10",0,"0",0,"0","0","0"]]`

func TestBinanceParsesKlines(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("symbol") != "BTCUSDT" {
			t.Errorf("symbol not forwarded: %s", r.URL.RawQuery)
		}
		w.Write([]byte(klinePage))
	}))
	defer srv.Close()

	b := NewBinance(srv.Client())
	b.base = srv.URL
	got, err := b.Candles(context.Background(), "btcusdt", Day1, dayAt(0), dayAt(5))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 bar, got %d", len(got))
	}
	c := got[0]
	if c.Open != 1 || c.High != 2 || c.Low != 0.5 || c.Close != 1.5 || c.Volume != 10 {
		t.Fatalf("OHLCV parsed wrong: %+v", c)
	}
}

func TestBinanceSurfacesHTTPErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"code":-1121,"msg":"Invalid symbol."}`))
	}))
	defer srv.Close()

	b := NewBinance(srv.Client())
	b.base = srv.URL
	if _, err := b.Candles(context.Background(), "NOPE", Day1, dayAt(0), dayAt(1)); err == nil {
		t.Fatal("an HTTP 400 must become an error")
	}
}

func TestBinanceRejectsUnknownInterval(t *testing.T) {
	b := NewBinance(http.DefaultClient)
	if _, err := b.Candles(context.Background(), "BTCUSDT", "13x", dayAt(0), dayAt(1)); err == nil {
		t.Fatal("an unsupported interval must be rejected")
	}
}

// Before the real symbol list is loaded, routing is a suffix guess and USDTRY
// looks like a Binance pair. It is not; Warm is what makes the difference.
func TestBinanceWarmReplacesTheSuffixGuess(t *testing.T) {
	b := NewBinance(http.DefaultClient)
	if !b.Supports("USDTRY") {
		t.Fatal("the fallback heuristic is expected to claim USDTRY")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"symbols":[{"symbol":"BTCUSDT","status":"TRADING"},
		                            {"symbol":"OLDCOIN","status":"BREAK"}]}`))
	}))
	defer srv.Close()
	b.hc = srv.Client()
	b.base = srv.URL

	if err := b.Warm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b.Supports("USDTRY") {
		t.Fatal("after warming, USDTRY must not be routed to Binance")
	}
	if !b.Supports("btcusdt") {
		t.Fatal("a real pair must still be claimed, case-insensitively")
	}
	if b.Supports("OLDCOIN") {
		t.Fatal("a non-trading symbol must not be claimed")
	}
}

func TestBinanceWarmFailureKeepsTheHeuristic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	b := NewBinance(srv.Client())
	b.base = srv.URL
	if err := b.Warm(context.Background()); err == nil {
		t.Fatal("a failed warm must report an error")
	}
	if !b.Supports("BTCUSDT") {
		t.Fatal("routing must keep working after a failed warm")
	}
}

func TestBinanceNeverClaimsYahooStyleSymbols(t *testing.T) {
	b := NewBinance(http.DefaultClient)
	for _, sym := range []string{"EURUSD=X", "GC=F", "^GSPC", "BRK.B"} {
		if b.Supports(sym) {
			t.Fatalf("%q must not route to Binance", sym)
		}
	}
}

/* ── Yahoo ──────────────────────────────────────────────────────────── */

const yahooChart = `{"chart":{"result":[{"timestamp":[1714521600,1714608000,1714694400],
 "indicators":{"quote":[{"open":[1,null,3],"high":[2,null,4],"low":[0.5,null,2.5],
 "close":[1.5,null,3.5],"volume":[10,null,30]}]}}],"error":null}}`

func TestYahooParsesChartAndSkipsNullBars(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("Yahoo answers 429 without a User-Agent; it must be sent")
		}
		w.Write([]byte(yahooChart))
	}))
	defer srv.Close()

	y := NewYahoo(srv.Client())
	y.base = srv.URL
	got, err := y.Candles(context.Background(), "EURUSD=X", Day1, dayAt(0), dayAt(10))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("the null-padded bar must be skipped: want 2, got %d", len(got))
	}
}

func TestYahooSurfacesChartErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found"}}}`))
	}))
	defer srv.Close()

	y := NewYahoo(srv.Client())
	y.base = srv.URL
	if _, err := y.Candles(context.Background(), "ZZZZ", Day1, dayAt(0), dayAt(1)); err == nil {
		t.Fatal("a chart error must surface")
	}
}

func TestYahooHasNoFourHourBar(t *testing.T) {
	y := NewYahoo(http.DefaultClient)
	for _, iv := range y.Intervals() {
		if iv == Hour4 {
			t.Fatal("Yahoo must not advertise a 4h bar")
		}
	}
	if _, err := y.Candles(context.Background(), "EURUSD=X", Hour4, dayAt(0), dayAt(1)); err == nil {
		t.Fatal("asking for 4h must fail rather than return something else")
	}
}

func TestYahooClampsIntradayHistory(t *testing.T) {
	var gotPeriod1 string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPeriod1 = r.URL.Query().Get("period1")
		w.Write([]byte(`{"chart":{"result":[],"error":null}}`))
	}))
	defer srv.Close()

	y := NewYahoo(srv.Client())
	y.base = srv.URL
	end := time.Now().UTC()
	// One-minute bars only reach back about a week.
	if _, err := y.Candles(context.Background(), "EURUSD=X", Min1, end.AddDate(-2, 0, 0), end); err != nil {
		t.Fatal(err)
	}
	secs, err := strconv.ParseInt(gotPeriod1, 10, 64)
	if err != nil {
		t.Fatalf("period1 not numeric: %q", gotPeriod1)
	}
	if got := end.Sub(time.Unix(secs, 0)); got > 8*24*time.Hour {
		t.Fatalf("1m history must be clamped to about a week, asked for %v", got)
	}
}

// TestYahooKeepsIntradayRangeInsideItsLimit: Yahoo measures its 60 day limit on
// its own clock and answers a window of exactly 60 days with a 422 ("must be
// within the last 60 days"), which left every 30m chart empty since the panel
// asks for 90 days. The clamp must leave a margin rather than land on the edge.
func TestYahooKeepsIntradayRangeInsideItsLimit(t *testing.T) {
	var p1, p2 string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p1, p2 = r.URL.Query().Get("period1"), r.URL.Query().Get("period2")
		w.Write([]byte(`{"chart":{"result":[],"error":null}}`))
	}))
	defer srv.Close()

	y := NewYahoo(srv.Client())
	y.base = srv.URL
	end := time.Now().UTC().Truncate(time.Second)
	day := 24 * time.Hour
	for _, c := range []struct {
		iv         Interval
		asked, max time.Duration
	}{
		{Min30, 90 * day, 59 * day},
		{Min15, 60 * day, 59 * day},
		{Min5, 60 * day, 59 * day},
		{Hour1, 800 * day, 729 * day},
	} {
		if _, err := y.Candles(context.Background(), "EURUSD=X", c.iv, end.Add(-c.asked), end); err != nil {
			t.Fatal(err)
		}
		s1, err1 := strconv.ParseInt(p1, 10, 64)
		s2, err2 := strconv.ParseInt(p2, 10, 64)
		if err1 != nil || err2 != nil {
			t.Fatalf("%s: period1/period2 sayı değil: %q %q", c.iv, p1, p2)
		}
		if got := time.Unix(s2, 0).Sub(time.Unix(s1, 0)); got > c.max {
			t.Errorf("%s: %.0f gün istendi, Yahoo'ya %.2f gün gitti; en fazla %.0f olmalıydı",
				c.iv, c.asked.Hours()/24, got.Hours()/24, c.max.Hours()/24)
		}
	}
}

func TestProvidersAdvertiseOnlyKnownIntervals(t *testing.T) {
	for _, p := range NewRegistry().Providers() {
		for _, iv := range p.Intervals() {
			if !iv.Valid() {
				t.Fatalf("%s advertises unknown interval %q", p.Name(), iv)
			}
		}
	}
}

// TestResolveRejectsAbsurdRefs guards a real finding: Yahoo is the fallback
// provider and claims every symbol, so without a length check any string at all
// resolved successfully and could be stored in the watchlist and polled forever.
func TestResolveRejectsAbsurdRefs(t *testing.T) {
	r := NewRegistry()
	for _, tc := range []struct {
		name string
		ref  string
	}{
		{"cok uzun", strings.Repeat("A", 5000)},
		{"saglayici onekli uzun", "yahoo:" + strings.Repeat("A", 5000)},
		{"kontrol karakteri", "BTC\x00USDT"},
		{"yeni satir", "BTC\nUSDT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := r.Resolve(tc.ref); err == nil {
				t.Fatalf("%q kabul edildi, reddedilmeliydi", tc.name)
			}
		})
	}

	// Gercek semboller etkilenmemeli.
	for _, ok := range []string{"BTCUSDT", "yahoo:EURUSD=X", "yahoo:^GSPC", "yahoo:DX-Y.NYB"} {
		if _, _, err := r.Resolve(ok); err != nil {
			t.Fatalf("%q reddedildi: %v", ok, err)
		}
	}
}

// TestBinancePaginationStopsWhenTheServerStopsAdvancing guards the paging loop
// against a server that answers every request with the same full page. Without
// a progress check the cursor is recomputed to the value it already held and
// the loop never ends.
func TestBinancePaginationStopsWhenTheServerStopsAdvancing(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Write(stuckPage())
	}))
	defer srv.Close()

	b := NewBinance(srv.Client())
	b.base = srv.URL

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.Candles(ctx, "BTCUSDT", Day1, dayAt(0), dayAt(5000))
	}()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatalf("Candles did not return: %d requests and still paging", hits.Load())
	}
	if n := hits.Load(); n > 2 {
		t.Fatalf("want the loop to stop as soon as the cursor stalls, got %d requests", n)
	}
}

// stuckPage is a full page whose bars always sit at the very start of the
// window, imitating a server that ignores startTime.
func stuckPage() []byte {
	var b strings.Builder
	b.WriteByte('[')
	for i := 0; i < binanceMaxLimit; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		// Every row carries the same timestamp band regardless of what was asked.
		fmt.Fprintf(&b, `[%d,"1","2","0.5","1.5","10"]`, dayAt(0).UnixMilli())
	}
	b.WriteByte(']')
	return []byte(b.String())
}

/* ── forex catalogue search ────────────────────────────────────────── */

// TestSearchFindsIndustryAliasesForFuturesAndIndices is the reason Alias
// exists: Yahoo has no true spot XAUUSD ticker, only the futures contract
// (GC=F), but a trader searching the sector's own name for the instrument
// should still find it.
func TestSearchFindsIndustryAliasesForFuturesAndIndices(t *testing.T) {
	r := NewRegistryWith(NewYahoo(nil))
	for _, tc := range []struct {
		query      string
		wantSymbol string
	}{
		{"xauusd", "yahoo:GC=F"},
		{"XAUUSD", "yahoo:GC=F"},
		{"xagusd", "yahoo:SI=F"},
		{"usoil", "yahoo:CL=F"},
		{"ukoil", "yahoo:BZ=F"},
		{"us500", "yahoo:^GSPC"},
		{"nas100", "yahoo:^NDX"},
		{"us30", "yahoo:^DJI"},
		{"ger40", "yahoo:^GDAXI"},
		{"dxy", "yahoo:DX-Y.NYB"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			out := r.Search(tc.query, 10)
			var found bool
			for _, m := range out {
				if m.Symbol == tc.wantSymbol {
					found = true
				}
			}
			if !found {
				t.Fatalf("%q araması %q sembolünü bulamadı: %+v", tc.query, tc.wantSymbol, out)
			}
		})
	}
}

// TestSearchStillFindsInstrumentsByTheirYahooSymbol keeps the existing lookup
// path working: the alias is additive, not a replacement.
func TestSearchStillFindsInstrumentsByTheirYahooSymbol(t *testing.T) {
	r := NewRegistryWith(NewYahoo(nil))
	out := r.Search("eurusd", 10)
	var found bool
	for _, m := range out {
		if m.Symbol == "yahoo:EURUSD=X" {
			found = true
		}
	}
	if !found {
		t.Fatalf("eurusd araması EURUSD=X'i bulamadı: %+v", out)
	}
}

// TestSearchAliasIsNotSentAsARef checks the ref a caller would actually fetch
// is still the provider's own symbol, never the display alias.
func TestSearchAliasIsNotSentAsARef(t *testing.T) {
	r := NewRegistryWith(NewYahoo(nil))
	for _, m := range r.Search("xauusd", 10) {
		if strings.Contains(m.Symbol, "XAUUSD") {
			t.Fatalf("alias sembol alanına sızmış: %+v", m)
		}
	}
}

func TestEmptyQueryReturnsTheWholeForexCatalogue(t *testing.T) {
	r := NewRegistryWith(NewYahoo(nil))
	out := r.Search("", 100)
	if len(out) < len(forexCatalogue) {
		t.Fatalf("boş sorgu tüm kataloğu döndürmeli: %d / %d", len(out), len(forexCatalogue))
	}
}
