package live

import (
	"encoding/json"
	"sync"
	"testing"
	"time"
)

// TestFrameIsTheWireFormat: a frame is exactly what the stream wrote before
// frames were shared — "data: ", json.Marshal of the event, a blank line —
// published or not, owner left out, HTML escaped as before.
func TestFrameIsTheWireFormat(t *testing.T) {
	when := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	events := []Event{
		{Type: "quote", Data: Quote{Symbol: "binance:BTCUSDT", Price: 101234.5, Time: when, Received: when}},
		{Type: "bar", Data: Bar{Symbol: "binance:BTCUSDT", Interval: "15m", Time: when, Close: 1, Closed: true}},
		{Type: "alert", Owner: "u:7", Data: map[string]any{"note": "<b>kırılım</b> & dönüş"}},
		{Type: "status", Data: Status{Source: "binance", Connected: true, Since: when}},
	}
	h := NewHub()
	defer h.Close()
	c, stop := h.Subscribe()
	defer stop()
	for _, ev := range events {
		payload, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		want := "data: " + string(payload) + "\n\n"

		got, err := ev.Frame()
		if err != nil || string(got) != want {
			t.Fatalf("yayınlanmamış %s: %q, %q beklenirdi (%v)", ev.Type, got, want, err)
		}
		h.Publish(ev)
		published := <-c
		got, err = published.Frame()
		if err != nil || string(got) != want {
			t.Fatalf("yayınlanmış %s: %q, %q beklenirdi (%v)", ev.Type, got, want, err)
		}
	}
}

// TestFrameIsEncodedOnce: the copies one Publish hands its subscribers share
// one encoding, however many ask for it at once.
func TestFrameIsEncodedOnce(t *testing.T) {
	h := NewHub()
	defer h.Close()
	var subs []<-chan Event
	for range 20 {
		c, stop := h.Subscribe()
		defer stop()
		subs = append(subs, c)
	}
	h.PublishQuote(Quote{Symbol: "X", Price: 1})

	frames := make([][]byte, len(subs))
	var wg sync.WaitGroup
	for i, c := range subs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ev := <-c
			frames[i], _ = ev.Frame()
		}()
	}
	wg.Wait()
	for i, f := range frames {
		if len(f) == 0 || &f[0] != &frames[0][0] {
			t.Fatalf("%d. abone kendi kodlamasını yaptı", i)
		}
	}

	// A new publish of the same quote is a new frame: the price may differ.
	h.PublishQuote(Quote{Symbol: "X", Price: 2})
	again, _ := (<-subs[0]).Frame()
	if &again[0] == &frames[0][0] {
		t.Fatal("yeni yayın eski kodlamayı kullandı")
	}
}

// BenchmarkFrameFanout is one quote sent to a thousand pages: encoded by
// each, as before, against encoded once and shared.
func BenchmarkFrameFanout(b *testing.B) {
	q := Quote{Symbol: "binance:BTCUSDT", Price: 101234.5, Open: 100000, High: 102000, Low: 99000,
		PrevClose: 100500, Change: 734.5, ChangePct: 0.73, Volume: 12345.6, QuoteVolume: 1.2e9,
		Bid: 101234, Ask: 101235, Spread: 1, Time: time.Now(), Received: time.Now()}
	const pages = 1000
	b.Run("each", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			ev := Event{Type: "quote", Data: q}
			for range pages {
				payload, _ := json.Marshal(ev)
				_ = "data: " + string(payload) + "\n\n"
			}
		}
	})
	b.Run("shared", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			ev := Event{Type: "quote", Data: q, frame: &frame{}}
			for range pages {
				_, _ = ev.Frame()
			}
		}
	})
}
