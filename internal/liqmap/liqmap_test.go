package liqmap

import (
	"context"
	"math"
	"os"
	"testing"
	"time"
)

// flat is hours of a market at 100 whose open interest grows by d each hour.
func flat(n int, d float64) []Bar {
	var bs []Bar
	for i := 0; i < n; i++ {
		bs = append(bs, Bar{Time: time.Unix(int64(i)*3600, 0), High: 100.1, Low: 99.9, Close: 100, OI: 1000 + float64(i)*d})
	}
	return bs
}

func TestPendingPlacesEachLeverage(t *testing.T) {
	open := pending(flat(3, 10))
	// Two hours of new positions, five leverages, long and short.
	if len(open) != 2*len(tiers)*2 {
		t.Fatalf("%d dilim", len(open))
	}
	for _, s := range open {
		if s.long && math.Abs(s.price-100*(1-1.0/100+mmr)) < 1e-9 {
			return // the 100x long at 99.5
		}
	}
	t.Fatal("100x long 99,5'te değil")
}

func TestPendingDropsWhatPriceRanThrough(t *testing.T) {
	bs := flat(3, 10)
	bs = append(bs, Bar{Time: time.Unix(3*3600, 0), High: 100.1, Low: 98.0, Close: 99, OI: bs[2].OI})
	for _, s := range pending(bs) {
		if s.long && s.price >= 98.0 {
			t.Fatalf("98'e inen bar %.2f'deki long'u likide etmedi", s.price)
		}
	}
}

func TestPendingClosesInProportion(t *testing.T) {
	bs := flat(2, 10)
	bs = append(bs, Bar{Time: time.Unix(2*3600, 0), High: 100.1, Low: 99.9, Close: 100, OI: bs[1].OI / 2})
	total := 0.0
	for _, s := range pending(bs) {
		total += s.usd
	}
	// 10 coins at ~100 opened, each side; half of the interest closed.
	if math.Abs(total-2*10*100/2) > 1 {
		t.Fatalf("kalan %.1f$", total)
	}
}

func TestZonesSideAndOrder(t *testing.T) {
	z := Estimate(flat(48, 10), 100)
	if len(z) == 0 {
		t.Fatal("bölge yok")
	}
	for _, x := range z {
		if x.Long != (x.High < 100) {
			t.Fatalf("yanlış taraf: %+v", x)
		}
	}
}

func TestStep(t *testing.T) {
	for p, want := range map[float64]float64{80000: 200, 96: 0.2, 2342: 5, 1.1: 0.0025} {
		if got := Step(p); math.Abs(got-want) > 1e-12 {
			t.Errorf("Step(%v) = %v, %v bekleniyordu", p, got, want)
		}
	}
}

func TestWatcherTellsAnEntryOnce(t *testing.T) {
	var sent []string
	w := New("BTCUSDT", nil, func(s string) { sent = append(sent, s) })
	clock := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return clock }
	w.zones = []Zone{{Long: true, Low: 78200, High: 78800}}
	w.OnPrice(79000) // where moves are measured from
	w.OnPrice(78900)
	if len(sent) != 0 {
		t.Fatalf("bölgeye girmeden gönderildi: %q", sent)
	}
	w.OnPrice(78700)
	if len(sent) != 1 || sent[0] != "💥 BTC long likidasyon bölgesine girdi: 78.2K–78.8K" {
		t.Fatalf("gönderilen: %q", sent)
	}
	w.OnPrice(79000)
	w.OnPrice(78500)
	if len(sent) != 1 {
		t.Fatalf("aynı bölge sessiz kalması gerekirken yine gönderildi: %q", sent)
	}
	clock = clock.Add(quiet + time.Minute)
	w.OnPrice(79000)
	w.OnPrice(78000) // straight through
	if len(sent) != 2 {
		t.Fatalf("içinden geçiş bildirilmedi: %q", sent)
	}
}

func TestWatcherFirstPriceInsideIsQuiet(t *testing.T) {
	var sent []string
	w := New("BTCUSDT", nil, func(s string) { sent = append(sent, s) })
	w.zones = []Zone{{Long: false, Low: 81900, High: 82500}}
	w.OnPrice(82000)
	w.OnPrice(82100)
	if len(sent) != 0 {
		t.Fatalf("başlangıçta içinde olunan bölge haber olarak gönderildi: %q", sent)
	}
}

// TestLiveZones prints the zones on Binance's data now. It reads the network,
// so it runs only when asked:
//
//	LIQMAP_LIVE=1 go test ./internal/liqmap -run TestLiveZones -v
func TestLiveZones(t *testing.T) {
	if os.Getenv("LIQMAP_LIVE") == "" {
		t.Skip("LIQMAP_LIVE=1 ile çalışır")
	}
	src := Binance{}
	bars, err := src.Bars(context.Background(), "BTCUSDT")
	if err != nil {
		t.Fatal(err)
	}
	price, err := src.Price(context.Background(), "BTCUSDT")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d saat (%s → %s), fiyat %.0f", len(bars), bars[0].Time.Format("01-02 15:04"), bars[len(bars)-1].Time.Format("01-02 15:04"), price)
	for _, z := range Estimate(bars, price) {
		t.Logf("%s ≈ %.0fM$", Message("BTCUSDT", z), z.USD/1e6)
	}
}
