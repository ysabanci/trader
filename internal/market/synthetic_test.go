package market

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func synthAt(now time.Time) *Synthetic {
	s := NewSynthetic(NewBinance(nil))
	s.now = func() time.Time { return now }
	return s
}

func TestSyntheticIsTheSameEveryTime(t *testing.T) {
	now := time.Date(2026, 12, 6, 14, 37, 12, 0, time.UTC)
	start, end := now.Add(-48*time.Hour), now
	a, err := synthAt(now).Candles(context.Background(), "BTCUSDT", Min15, start, end)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := synthAt(now).Candles(context.Background(), "BTCUSDT", Min15, start, end)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("aynı istek farklı mumlar verdi")
	}
	if len(a) != 192 {
		t.Fatalf("48 saatte 192 mum beklendi, %d", len(a))
	}
	for i, c := range a {
		if c.Low > c.Open || c.Low > c.Close || c.High < c.Open || c.High < c.Close || c.Low <= 0 {
			t.Fatalf("mum %d tutarsız: %+v", i, c)
		}
		if i > 0 && c.Open != a[i-1].Close {
			t.Fatalf("mum %d bir öncekinin kapanışından açılmadı", i)
		}
	}
	if eth, _ := synthAt(now).Candles(context.Background(), "ETHUSDT", Min15, start, end); eth[0].Open > 10000 {
		t.Fatalf("ETH kendi düzeyinde değil: %v", eth[0].Open)
	}
}

func TestSyntheticBarsOpenWhereTheProvidersDo(t *testing.T) {
	now := time.Date(2026, 12, 6, 14, 37, 12, 0, time.UTC) // a Sunday
	weeks, _ := synthAt(now).Candles(context.Background(), "BTCUSDT", Week1, now.Add(-30*24*time.Hour), now)
	for _, c := range weeks {
		if c.Time.Weekday() != time.Monday || c.Time.Hour() != 0 {
			t.Fatalf("hafta pazartesi 00:00'da açılmadı: %v", c.Time)
		}
	}
	// [start, end): a bar opening at end is not included; one at start is.
	start := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	hours, _ := synthAt(now).Candles(context.Background(), "BTCUSDT", Hour1, start, start.Add(3*time.Hour))
	if len(hours) != 3 || !hours[0].Time.Equal(start) {
		t.Fatalf("[10:00, 13:00) için 3 saat beklendi: %d, ilk %v", len(hours), hours[0].Time)
	}
}

// The newest bar is forming: it ends at now and closes where the quote is,
// and a later clock moves it.
func TestSyntheticNewestBarMovesWithTheClock(t *testing.T) {
	now := time.Date(2026, 12, 6, 14, 37, 12, 0, time.UTC)
	s := synthAt(now)
	cs, _ := s.Candles(context.Background(), "BTCUSDT", Min1, now.Add(-10*time.Minute), now.Add(time.Hour))
	last := cs[len(cs)-1]
	if !last.Time.Equal(time.Date(2026, 12, 6, 14, 37, 0, 0, time.UTC)) {
		t.Fatalf("son mum şimdiki dakikada değil: %v", last.Time)
	}
	q, _ := s.Quote(context.Background(), "BTCUSDT")
	if q.Price != last.Close {
		t.Fatalf("kotasyon %v, son mum kapanışı %v", q.Price, last.Close)
	}
	moved := false
	for i := 1; i <= 60 && !moved; i++ {
		q2, _ := synthAt(now.Add(time.Duration(i)*time.Second)).Quote(context.Background(), "BTCUSDT")
		moved = q2.Price != q.Price
	}
	if !moved {
		t.Fatal("bir dakikada fiyat hiç oynamadı")
	}
}

// A longer bar's range covers the shorter bars inside it: their opens and
// closes are among its samples.
func TestSyntheticTimeframesAgree(t *testing.T) {
	now := time.Date(2026, 12, 6, 14, 37, 12, 0, time.UTC)
	s := synthAt(now)
	start := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	hour, _ := s.Candles(context.Background(), "SOLUSDT", Hour1, start, start.Add(time.Hour))
	mins, _ := s.Candles(context.Background(), "SOLUSDT", Min1, start, start.Add(time.Hour))
	if len(hour) != 1 || len(mins) != 60 {
		t.Fatalf("1 saat / 60 dakika beklendi: %d / %d", len(hour), len(mins))
	}
	h := hour[0]
	if h.Open != mins[0].Open || h.Close != mins[59].Close {
		t.Fatalf("saat açılış/kapanışı dakikalarınkiyle aynı değil")
	}
	for _, m := range mins {
		if m.Open > h.High || m.Open < h.Low || m.Close > h.High || m.Close < h.Low {
			t.Fatalf("dakika %v saatin aralığı dışında", m.Time)
		}
	}
}

// The chart takes a Binance instrument's precision from the places its bars
// use, so every price has to print on the tick: BTC to the cent.
func TestSyntheticPricesSitOnTheTick(t *testing.T) {
	now := time.Date(2026, 12, 6, 14, 37, 12, 0, time.UTC)
	cs, _ := synthAt(now).Candles(context.Background(), "BTCUSDT", Min1, now.Add(-3*time.Hour), now)
	for _, c := range cs {
		for _, v := range []float64{c.Open, c.High, c.Low, c.Close} {
			s := strconv.FormatFloat(v, 'f', -1, 64)
			if dot := strings.IndexByte(s, '.'); dot >= 0 && len(s)-dot-1 > 2 {
				t.Fatalf("BTC fiyatı kuruşta değil: %s", s)
			}
		}
	}
	fx := NewSynthetic(NewYahoo(nil))
	fx.now = func() time.Time { return now }
	q, _ := fx.Quote(context.Background(), "EURUSD=X")
	if s := strconv.FormatFloat(q.Price, 'f', -1, 64); len(s) > 7 {
		t.Fatalf("EURUSD beş basamaktan uzun: %s", s)
	}
}

func TestSyntheticSpotCanBeSearched(t *testing.T) {
	r := NewSyntheticRegistry()
	found := map[string]bool{}
	for _, m := range r.Search("ETH", 20) {
		found[m.Symbol] = true
	}
	if !found["binance:ETHUSDT"] {
		t.Fatalf("ETHUSDT bulunamadı: %v", found)
	}
}

func TestSyntheticRegistryRoutesLikeTheLiveOne(t *testing.T) {
	r := NewSyntheticRegistry()
	for _, ref := range []string{"binance:BTCUSDT", "binancef:XAUUSDT", "yahoo:EURUSD=X", "hl:SP500"} {
		p, sym, err := r.Resolve(ref)
		if err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		if _, ok := p.(*Synthetic); !ok {
			t.Fatalf("%s sentetik değil: %T", ref, p)
		}
		q, err := r.Quote(context.Background(), ref)
		if err != nil || q.Price <= 0 || q.Symbol != ref {
			t.Fatalf("%s (%s) kotasyonu: %+v %v", ref, sym, q, err)
		}
	}
}
