package ictalert

import (
	"context"
	"strings"
	"testing"
	"time"

	"trader/internal/ict"
	"trader/internal/market"
)

// series is thirty hourly bars drifting sideways, then an up-run into a high
// and a candle closing below where that run began — at 99.7, the open of the
// last sideways bar, which closed up and so is the run's first: a bearish
// change in the state of delivery at the last bar.
func series(t0 time.Time) []market.Candle {
	var cs []market.Candle
	p := 100.0
	add := func(o, c float64) {
		hi, lo := max(o, c)+0.2, min(o, c)-0.2
		cs = append(cs, market.Candle{Time: t0.Add(time.Duration(len(cs)) * time.Hour), Open: o, High: hi, Low: lo, Close: c})
	}
	for i := 0; i < 30; i++ {
		if i%2 == 0 {
			add(p, p-0.3)
		} else {
			add(p-0.3, p)
		}
	}
	add(100, 101)
	add(101, 102)
	add(102, 103)
	add(103, 99.5) // closes below 99.7
	return cs
}

type rig struct {
	w    *Watcher
	all  []market.Candle
	sent []string
	now  time.Time
}

func newRig(t *testing.T, startAt int) *rig {
	t.Helper()
	t0 := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	r := &rig{all: series(t0)}
	r.w = New("binance:BTCUSDT", []market.Interval{market.Hour1},
		func(_ context.Context, _ string, _ market.Interval, from, to time.Time) ([]market.Candle, error) {
			var out []market.Candle
			for _, c := range r.all {
				if !c.Time.Before(from) && c.Time.Before(to) {
					out = append(out, c)
				}
			}
			return out, nil
		},
		func(e Event) { r.sent = append(r.sent, e.Text) })
	r.w.now = func() time.Time { return r.now }
	// Start just after bar startAt closed.
	r.now = t0.Add(time.Duration(startAt+1)*time.Hour + time.Second)
	r.w.begin()
	return r
}

// closeBar moves the clock past bar i's close and reads.
func (r *rig) closeBar(i int) {
	r.now = r.all[i].Time.Add(time.Hour + settle + time.Second)
	r.w.Check(context.Background())
}

func cisdSent(sent []string) []string {
	var out []string
	for _, s := range sent {
		if strings.Contains(s, "CISD") {
			out = append(out, s)
		}
	}
	return out
}

func TestWatcherSendsWhatTheCloseMadeAFact(t *testing.T) {
	cs := series(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
	last := len(cs) - 1
	if got := ict.FindCISD(cs); len(got) == 0 || got[len(got)-1].At != cs[last].Time.Unix() || got[len(got)-1].Dir != ict.Down {
		t.Fatalf("örnek seride son barda aşağı CISD yok: %+v", got)
	}
	r := newRig(t, last-1)
	r.closeBar(last)
	got := cisdSent(r.sent)
	if len(got) != 1 || got[0] != "⚡ BTC 1h CISD ↓ 99.700" {
		t.Fatalf("gönderilen: %q", r.sent)
	}
	r.closeBar(last) // the same close again
	if len(cisdSent(r.sent)) != 1 {
		t.Fatalf("aynı olay ikinci kez gönderildi: %q", r.sent)
	}
}

func TestWatcherKeepsHistoryQuiet(t *testing.T) {
	cs := series(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
	r := newRig(t, len(cs)-1) // started after the change closed
	r.now = r.now.Add(time.Hour + settle)
	r.w.Check(context.Background())
	if len(r.sent) != 0 {
		t.Fatalf("başlamadan önceki olay haber olarak gönderildi: %q", r.sent)
	}
}

func TestWatcherRetriesWithoutTheClosedBar(t *testing.T) {
	cs := series(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))
	last := len(cs) - 1
	r := newRig(t, last-1)
	full := r.all
	closed := full[last].Time.Add(time.Hour)
	r.all = full[:last] // the provider has not got the closed bar yet
	r.now = closed.Add(settle + time.Second)
	r.w.Check(context.Background())
	if len(r.sent) != 0 || r.w.done[market.Hour1].Equal(closed) {
		t.Fatalf("eksik okuma kapanmış sayıldı: done %v", r.w.done[market.Hour1])
	}
	r.all = full
	r.w.Check(context.Background())
	if len(cisdSent(r.sent)) != 1 {
		t.Fatalf("bar gelince okunmadı: %q", r.sent)
	}
}

func TestSMTWords(t *testing.T) {
	v := ict.Divergence{Dir: ict.Down, PriceFrom: 81000, PriceTo: 81200}
	if got := smtWhat(v, "BTC", "ETH"); got != "BTC yeni tepe 81.2K, ETH yapmadı" {
		t.Fatalf("%q", got)
	}
	v = ict.Divergence{Dir: ict.Up, PriceFrom: 75700, PriceTo: 76000}
	if got := smtWhat(v, "BTC", "ETH"); got != "ETH yeni dip yaptı, BTC yapmadı (76.0K)" {
		t.Fatalf("%q", got)
	}
}
