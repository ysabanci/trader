package live

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"trader/internal/market"
)

// TestHubConcurrent hammers the hub the way a running terminal does: collectors
// publishing while panels come and go. Run under -race this is the check that
// the shared quote and status maps are actually guarded.
func TestHubConcurrent(t *testing.T) {
	h := NewHub()
	var wg sync.WaitGroup
	stop := make(chan struct{})

	// Publishers.
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				h.PublishQuote(Quote{Symbol: fmt.Sprintf("binance:SYM%d", n), Price: float64(n) + 1})
				h.PublishBar(Bar{Symbol: "binance:SYM", Interval: "1m"})
				h.PublishStatus(Status{Source: "test", Connected: true})
			}
		}(i)
	}

	// Subscribers that attach, read a little and leave.
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 40; j++ {
				ch, cancel := h.Subscribe()
				for k := 0; k < 5; k++ {
					select {
					case <-ch:
					case <-time.After(20 * time.Millisecond):
					}
				}
				cancel()
			}
		}()
	}

	// Readers of the snapshot state.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			_ = h.Quotes()
			_ = h.Statuses()
			_ = h.Subscribers()
		}
	}()

	time.Sleep(300 * time.Millisecond)
	close(stop)
	wg.Wait()

	if got := len(h.Quotes()); got != 4 {
		t.Fatalf("4 sembol bekleniyordu, %d bulundu", got)
	}
}

// TestHubCloseUnblocksSubscribers is the shutdown path: closing must end every
// stream, and must stay safe if a collector is still publishing into it.
func TestHubCloseUnblocksSubscribers(t *testing.T) {
	h := NewHub()
	var chans []<-chan Event
	for i := 0; i < 5; i++ {
		ch, _ := h.Subscribe()
		chans = append(chans, ch)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			h.PublishQuote(Quote{Symbol: "x", Price: 1})
		}
	}()

	h.Close()
	wg.Wait()

	for i, ch := range chans {
		deadline := time.After(time.Second)
		for {
			select {
			case _, ok := <-ch:
				if !ok {
					goto next
				}
			case <-deadline:
				t.Fatalf("abone %d kapanmadı", i)
			}
		}
	next:
	}

	// Subscribing after close must not hand back a channel that never closes.
	ch, cancel := h.Subscribe()
	defer cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("kapalı hub'dan olay geldi")
		}
	case <-time.After(time.Second):
		t.Fatal("kapalı hub açık bir kanal döndürdü")
	}
}

// TestQuoteCarriesForward checks the merge rule: a poll that only knows the
// price must not blank the session fields a full ticker already filled in.
func TestQuoteCarriesForward(t *testing.T) {
	h := NewHub()
	h.PublishQuote(Quote{Symbol: "s", Price: 100, Open: 90, High: 110, Low: 80, PrevClose: 95, Volume: 5})
	h.PublishQuote(Quote{Symbol: "s", Price: 105})

	q := h.Quotes()["s"]
	if q.Open != 90 || q.High != 110 || q.Low != 80 || q.Volume != 5 {
		t.Fatalf("oturum alanları korunmadı: %+v", q)
	}
	if q.PrevClose != 95 {
		t.Fatalf("prevClose korunmadı: %+v", q)
	}
	// Change must be recomputed from the carried-forward previous close.
	if want := 105 - 95.0; q.Change != want {
		t.Fatalf("change %v, beklenen %v", q.Change, want)
	}
}

// TestReceivedStampedOnPublish is what lets the panel tell a stalled feed apart
// from a quiet market: the market timestamp may be old for a polled instrument
// even when the pipeline is healthy, so freshness has to be measured separately.
func TestReceivedStampedOnPublish(t *testing.T) {
	h := NewHub()
	old := time.Now().Add(-20 * time.Minute).UTC()
	before := time.Now().UTC()
	h.PublishQuote(Quote{Symbol: "yahoo:EURUSD=X", Price: 1.15, Time: old})

	q := h.Quotes()["yahoo:EURUSD=X"]
	if !q.Time.Equal(old) {
		t.Fatalf("piyasa zaman damgası değişti: %v", q.Time)
	}
	if q.Received.Before(before) {
		t.Fatalf("Received damgalanmadı: %v", q.Received)
	}
	if age := time.Since(q.Received); age > time.Minute {
		t.Fatalf("Received taze değil: %v", age)
	}
}

/* ── manager ────────────────────────────────────────────────────────── */

type fakeSource struct {
	mu    sync.Mutex
	calls int
	fail  bool
}

func (f *fakeSource) LastPrice(context.Context, string) (float64, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.fail {
		return 0, time.Time{}, fmt.Errorf("besleme yok")
	}
	return 1.2345, time.Now(), nil
}

func (f *fakeSource) Quote(context.Context, string) (market.Quote, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.fail {
		return market.Quote{}, fmt.Errorf("besleme yok")
	}
	return market.Quote{Price: 1.2345, PrevClose: 1.2000, High: 1.24, Low: 1.19, Time: time.Now()}, nil
}

func (f *fakeSource) Candles(_ context.Context, _ string, _ market.Interval, _, _ time.Time) ([]market.Candle, error) {
	if f.fail {
		return nil, fmt.Errorf("besleme yok")
	}
	return []market.Candle{
		{Time: time.Now().Add(-24 * time.Hour), Open: 1, High: 2, Low: 0.5, Close: 1.1},
		{Time: time.Now(), Open: 1.1, High: 1.3, Low: 1.0, Close: 1.2},
	}, nil
}

// TestManagerSubscriptionChurn changes what the user is looking at from several
// goroutines at once, which is what a fast click through the watchlist does.
func TestManagerSubscriptionChurn(t *testing.T) {
	h := NewHub()
	m := NewManager(h, &fakeSource{})

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				m.SetWatchlist([]string{
					fmt.Sprintf("binance:BTC%dUSDT", n),
					"yahoo:EURUSD=X",
					"yahoo:GC=F",
				})
				m.SetChart(fmt.Sprintf("viewer-%d", n), fmt.Sprintf("binance:ETH%dUSDT", j%3), "15m")
			}
		}(i)
	}
	wg.Wait()
}

// TestPollerPreservesSymbolCase guards the bug where the poller was handed
// lower-cased references and the watchlist could never match its own quote.
func TestPollerPreservesSymbolCase(t *testing.T) {
	h := NewHub()
	m := NewManager(h, &fakeSource{})
	m.SetWatchlist([]string{"yahoo:EURUSD=X", "binance:BTCUSDT"})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	m.poller.round(ctx)

	if _, ok := h.Quotes()["yahoo:EURUSD=X"]; !ok {
		t.Fatalf("sembol büyük/küçük harfi bozuldu: %v", keys(h.Quotes()))
	}
}

// TestPollerSurvivesFailures keeps polling when the source is down; a provider
// outage must not end the collector.
func TestPollerSurvivesFailures(t *testing.T) {
	h := NewHub()
	src := &fakeSource{fail: true}
	m := NewManager(h, src)
	m.SetWatchlist([]string{"yahoo:EURUSD=X"})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for i := 0; i < 3; i++ {
		m.poller.round(ctx)
	}
	if src.calls < 3 {
		t.Fatalf("hata sonrası yoklama durdu: %d çağrı", src.calls)
	}
	if len(h.Quotes()) != 0 {
		t.Fatal("besleme yokken uydurma kotasyon yayınlandı")
	}
}

/* ── polled chart bars ──────────────────────────────────────────────── */

// barSource answers Candles with a fixed series and records every call.
type barSource struct {
	fakeSource
	mu    sync.Mutex
	bars  []market.Candle
	asked []string
}

func (b *barSource) Candles(_ context.Context, ref string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.asked = append(b.asked, ref+" "+string(iv))
	var out []market.Candle
	for _, c := range b.bars {
		if !c.Time.Before(start) && c.Time.Before(end) {
			out = append(out, c)
		}
	}
	return out, nil
}

func (b *barSource) calls() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.asked...)
}

// pollBars runs one poller round against a fixed clock and returns the bar
// events it published.
func pollBars(t *testing.T, m *Manager, now time.Time) []Bar {
	t.Helper()
	ch, cancel := m.Hub.Subscribe()
	defer cancel()
	m.poller.now = func() time.Time { return now }
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	m.poller.round(ctx)
	var out []Bar
	for {
		select {
		case ev := <-ch:
			if b, ok := ev.Data.(Bar); ok {
				out = append(out, b)
			}
		default:
			return out
		}
	}
}

func newBarManager(now time.Time) (*Manager, *barSource) {
	src := &barSource{bars: []market.Candle{
		{Time: now.Add(-3 * time.Minute).Truncate(time.Minute), Open: 1.10, High: 1.11, Low: 1.09, Close: 1.105},
		{Time: now.Add(-2 * time.Minute).Truncate(time.Minute), Open: 1.105, High: 1.12, Low: 1.10, Close: 1.115},
		{Time: now.Truncate(time.Minute), Open: 1.115, High: 1.116, Low: 1.114, Close: 1.1155},
	}}
	m := NewManager(NewHub(), src)
	m.now = func() time.Time { return now }
	return m, src
}

// TestPollerPublishesBarsForAPolledChart is the frozen EURUSD chart: without a
// bar event the panel never advances a candle, and only Binance produced any.
func TestPollerPublishesBarsForAPolledChart(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 40, 0, time.UTC)
	m, _ := newBarManager(now)
	m.SetChart("izleyici", "yahoo:EURUSD=X", "1m")

	bars := pollBars(t, m, now)
	if len(bars) != 2 {
		t.Fatalf("iki bar olayı bekleniyordu, %d geldi: %+v", len(bars), bars)
	}
	prev, last := bars[0], bars[1]
	for _, b := range bars {
		if b.Symbol != "yahoo:EURUSD=X" || b.Interval != "1m" {
			t.Fatalf("yanlış bar kimliği: %+v", b)
		}
	}
	if want := time.Date(2026, 9, 29, 9, 58, 0, 0, time.UTC); !prev.Time.Equal(want) || !prev.Closed {
		t.Errorf("önceki bar %v kapalı=%v, beklenen %v kapalı", prev.Time, prev.Closed, want)
	}
	if want := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC); !last.Time.Equal(want) || last.Closed {
		t.Errorf("son bar %v kapalı=%v, beklenen %v oluşuyor", last.Time, last.Closed, want)
	}
	if last.Close != 1.1155 {
		t.Errorf("son bar kapanışı %v", last.Close)
	}

	// Once its minute is over the last bar is reported closed too.
	bars = pollBars(t, m, now.Add(time.Minute))
	if len(bars) != 2 || !bars[1].Closed {
		t.Fatalf("süresi dolan son bar kapalı sayılmadı: %+v", bars)
	}
}

// TestPollerLeavesBinanceChartsToTheirStream: the kline stream moves a Binance
// chart; polling it as well would send every bar twice.
func TestPollerLeavesBinanceChartsToTheirStream(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 40, 0, time.UTC)
	m, src := newBarManager(now)
	m.SetChart("izleyici", "binance:BTCUSDT", "1m")
	m.SetChart("başka", "binance:ETHUSDT", "1s")

	if bars := pollBars(t, m, now); len(bars) != 0 {
		t.Fatalf("Binance chart'ı için poller bar yayınladı: %+v", bars)
	}
	if c := src.calls(); len(c) != 0 {
		t.Fatalf("Binance chart'ı için mum istendi: %v", c)
	}
}

// TestPollerStopsWhenTheChartCloses: a chart nobody looks at any more must not
// keep costing a request every round.
func TestPollerStopsWhenTheChartCloses(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 40, 0, time.UTC)
	m, _ := newBarManager(now)

	m.SetChart("izleyici", "yahoo:EURUSD=X", "1m")
	if bars := pollBars(t, m, now); len(bars) == 0 {
		t.Fatal("açık chart için bar yayınlanmadı")
	}
	m.SetChart("izleyici", "", "")
	if bars := pollBars(t, m, now); len(bars) != 0 {
		t.Fatalf("kapanan chart için bar yayınlandı: %+v", bars)
	}

	// The same, by the viewer going quiet.
	m.SetChart("izleyici", "yahoo:EURUSD=X", "1m")
	later := now.Add(chartIdle + time.Minute)
	m.now = func() time.Time { return later }
	if m.expireCharts() {
		m.apply()
	}
	if bars := pollBars(t, m, now); len(bars) != 0 {
		t.Fatalf("süresi dolan chart için bar yayınlandı: %+v", bars)
	}
}

// TestPollerAsksOncePerChart: two viewers on the same symbol and timeframe are
// one chart to poll, not two requests.
func TestPollerAsksOncePerChart(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 40, 0, time.UTC)
	m, src := newBarManager(now)
	m.SetChart("birinci", "yahoo:EURUSD=X", "1m")
	m.SetChart("ikinci", "yahoo:EURUSD=X", "1m")

	pollBars(t, m, now)
	if c := src.calls(); len(c) != 1 || c[0] != "yahoo:EURUSD=X 1m" {
		t.Fatalf("tek istek bekleniyordu: %v", c)
	}
}

// TestBinanceTickerParsing pins the case-collision fix: Binance separates the
// event type ("e") from the event time ("E") by case alone, and an undeclared
// uppercase key lands on a lowercase string field and drops the whole message.
func TestBinanceTickerParsing(t *testing.T) {
	h := NewHub()
	b := NewBinance(h)
	raw := []byte(`{"stream":"btcusdt@ticker","data":{
		"e":"24hrTicker","E":1700000000000,"s":"BTCUSDT","p":"100.5","P":"1.08",
		"w":"64000","x":"63000","c":"64275.79","Q":"0.01","b":"64275.78","B":"1",
		"a":"64275.80","A":"2","o":"63600","h":"64800","l":"62500","v":"14501.4",
		"q":"900000000","O":1699913600000,"C":1700000000000,"F":1,"L":2,"n":3}}`)
	b.handle(raw)

	q, ok := h.Quotes()["binance:BTCUSDT"]
	if !ok {
		t.Fatal("ticker düştü, kotasyon yayınlanmadı")
	}
	for _, c := range []struct {
		name     string
		got, exp float64
	}{
		{"price", q.Price, 64275.79},
		{"open", q.Open, 63600},
		{"high", q.High, 64800},
		{"low", q.Low, 62500},
		{"changePct", q.ChangePct, 1.08},
		{"volume", q.Volume, 14501.4},
		{"bid", q.Bid, 64275.78},
		{"ask", q.Ask, 64275.80},
	} {
		if c.got != c.exp {
			t.Errorf("%s = %v, beklenen %v", c.name, c.got, c.exp)
		}
	}
	if q.Spread <= 0 {
		t.Errorf("makas hesaplanmadı: %v", q.Spread)
	}
}

// TestBinanceKlineParsing covers the candle stream the open chart rides on.
//
// The payload is a real frame from stream.binance.com. The fixture this test
// used before left out "L" (last trade ID) and "V" (taker volume), which is
// exactly what hid the bug: with them present an undeclared "L" lands on the
// string Low field, decoding fails and no bar is published at all; and even
// decoded, "T" and "V" would have overwritten the open time and the volume.
func TestBinanceKlineParsing(t *testing.T) {
	h := NewHub()
	b := NewBinance(h)
	ch, cancel := h.Subscribe()
	defer cancel()

	b.handle([]byte(`{"stream":"btcusdt@kline_1m","data":{"e":"kline","E":1790720934026,"s":"BTCUSDT","k":{"t":1790720880000,"T":1790720939999,"s":"BTCUSDT","i":"1m","f":6723226162,"L":6723226242,"o":"83616.00000000","c":"83616.00000000","h":"83616.01000000","l":"83616.00000000","v":"0.95113000","n":81,"x":false,"q":"79529.68830530","V":"0.22253000","Q":"18607.07070530","B":"0"}}}`))

	select {
	case ev := <-ch:
		bar, ok := ev.Data.(Bar)
		if !ok {
			t.Fatalf("bar bekleniyordu, %T geldi", ev.Data)
		}
		if bar.Symbol != "binance:BTCUSDT" || bar.Interval != "1m" {
			t.Fatalf("yanlış bar kimliği: %+v", bar)
		}
		if want := time.UnixMilli(1790720880000).UTC(); !bar.Time.Equal(want) {
			t.Fatalf("bar zamanı %v, beklenen açılış %v (kapanış zamanı T değil)", bar.Time, want)
		}
		for _, c := range []struct {
			name     string
			got, exp float64
		}{
			{"open", bar.Open, 83616},
			{"high", bar.High, 83616.01},
			{"low", bar.Low, 83616},
			{"close", bar.Close, 83616},
			{"volume", bar.Volume, 0.95113}, // not the taker volume "V"
		} {
			if c.got != c.exp {
				t.Errorf("%s = %v, beklenen %v", c.name, c.got, c.exp)
			}
		}
		if bar.Closed {
			t.Fatalf("oluşan bar kapanmış sayıldı: %+v", bar)
		}
	case <-time.After(time.Second):
		t.Fatal("kline yayınlanmadı")
	}
}

// TestSetStreamsIdempotent makes sure an unchanged watchlist does not trigger a
// reconnect; churning the socket on every repaint would be a quiet rate-limit
// problem rather than a visible bug.
func TestSetStreamsIdempotent(t *testing.T) {
	b := NewBinance(NewHub())
	b.SetStreams([]string{"btcusdt@ticker", "ethusdt@ticker"})
	drain(b.wake)

	b.SetStreams([]string{"ethusdt@ticker", "btcusdt@ticker"}) // same set, other order
	if len(b.wake) != 0 {
		t.Fatal("değişmemiş akış kümesi yeniden bağlanma tetikledi")
	}

	b.SetStreams([]string{"btcusdt@ticker"})
	if len(b.wake) != 1 {
		t.Fatal("değişen akış kümesi yeniden bağlanma tetiklemedi")
	}
}

func drain(ch chan struct{}) {
	select {
	case <-ch:
	default:
	}
}

func keys(m map[string]Quote) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
