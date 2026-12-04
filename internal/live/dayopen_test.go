package live

import (
	"fmt"
	"testing"
	"time"
)

// TestCryptoChangeFromTheDaysOpen: once today's daily candle is known, a
// Binance quote measures its change from the day's open (00:00 UTC, as the
// daily candle and TradingView do), not over a rolling 24 hours, and carries
// the day's own range and volume. Yesterday's candle is not used for today.
func TestCryptoChangeFromTheDaysOpen(t *testing.T) {
	h := NewHub()
	b := NewBinance(h)
	day := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	now := day.Add(9 * time.Hour)
	ticker := fmt.Sprintf(`{"e":"24hrTicker","E":%d,"s":"SOLUSDT","p":"-1.58","P":"-2.21","x":"71.06","c":"69.48","o":"71.06","h":"72.10","l":"68.90","v":"900000","q":"63000000","b":"69.47","a":"69.49"}`, now.UnixMilli())

	// Before the day's candle arrives: the ticker's own figures.
	b.handleTicker([]byte(ticker))
	if q := h.Quotes()["binance:SOLUSDT"]; q.ChangePct != -2.21 {
		t.Fatalf("gün mumu yokken 24 saatlik değişim beklenirdi: %+v", q)
	}

	b.SetQuiet([]string{"solusdt@kline_1d"})
	kline := func(start time.Time) string {
		return fmt.Sprintf(`{"e":"kline","E":%d,"s":"SOLUSDT","k":{"t":%d,"T":%d,"s":"SOLUSDT","i":"1d","o":"70.55","c":"69.48","h":"71.20","l":"69.00","v":"400000","q":"28000000","x":false}}`,
			now.UnixMilli(), start.UnixMilli(), start.Add(24*time.Hour).UnixMilli()-1)
	}
	ch, cancel := h.Subscribe()
	defer cancel()
	b.handleKline([]byte(kline(day)))
	b.handleTicker([]byte(ticker))
	q := h.Quotes()["binance:SOLUSDT"]
	want := (69.48 - 70.55) / 70.55 * 100
	if q.Open != 70.55 || q.PrevClose != 70.55 || q.High != 71.20 || q.Low != 69.00 || q.Volume != 400000 || abs(q.ChangePct-want) > 1e-9 {
		t.Fatalf("günün açılışına göre değil: %+v (%.4f bekleniyordu)", q, want)
	}
	// The quiet day candle was read, not broadcast as a bar.
	for done := false; !done; {
		select {
		case ev := <-ch:
			if ev.Type == "bar" {
				t.Fatalf("sessiz gün mumu yayınlandı: %+v", ev.Data)
			}
		default:
			done = true
		}
	}

	// A daily chart open on it: its bars are broadcast.
	b.SetQuiet(nil)
	b.handleKline([]byte(kline(day)))
	select {
	case ev := <-ch:
		if ev.Type != "bar" {
			t.Fatalf("grafikteki gün mumu yayınlanmadı: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("grafikteki gün mumu yayınlanmadı")
	}

	// Yesterday's candle says nothing about today.
	b2 := NewBinance(NewHub())
	b2.handleKline([]byte(kline(day.Add(-24 * time.Hour))))
	b2.handleTicker([]byte(ticker))
	if q := b2.hub.Quotes()["binance:SOLUSDT"]; q.ChangePct != -2.21 {
		t.Fatalf("dünün mumu bugüne uygulandı: %+v", q)
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
