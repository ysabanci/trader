package live

import (
	"fmt"
	"testing"
	"time"

	"trader/internal/level"
)

// Gold's stream arrives at the contract's price and leaves at spot's, its quotes and
// its bars alike; the other perpetuals' leave as they came.
func TestGoldsStreamIsAtSpot(t *testing.T) {
	h := NewHub()
	b := NewBinanceFutures(h)
	open := time.Date(2026, 12, 27, 23, 0, 0, 0, time.UTC)
	b.levels = &level.Levels{}
	b.levels.Set(open.Add(-time.Hour), 0.9985)
	now := open.Add(8 * time.Hour)
	ticker := `{"e":"24hrTicker","E":%d,"s":"%s","p":"10.00","P":"0.27","c":"3600.00","o":"3590.00","h":"3610.00","l":"3580.00","v":"9","q":"9","b":"3599.90","a":"3600.10"}`
	b.handleTicker([]byte(fmt.Sprintf(ticker, now.UnixMilli(), "XAUUSDT")))
	b.handleTicker([]byte(fmt.Sprintf(ticker, now.UnixMilli(), "XAGUSDT")))
	if q := h.Quotes()[level.Gold]; q.Price != 3594.6 || q.Bid != 3594.5 || q.Ask != 3594.7 || q.High != 3604.59 || q.ChangePct != 0.27 {
		t.Errorf("altın %+v", q)
	}
	if q := h.Quotes()["binancef:XAGUSDT"]; q.Price != 3600 {
		t.Errorf("gümüş %+v", q)
	}

	ch, cancel := h.Subscribe()
	defer cancel()
	b.handleKline([]byte(fmt.Sprintf(`{"e":"kline","E":%d,"s":"XAUUSDT","k":{"t":%d,"T":%d,"s":"XAUUSDT","i":"15m","o":"3600","c":"3602","h":"3605","l":"3599","v":"4","q":"4","x":true}}`,
		now.UnixMilli(), now.UnixMilli(), now.Add(15*time.Minute).UnixMilli()-1)))
	select {
	case ev := <-ch:
		bar, ok := ev.Data.(Bar)
		if !ok || bar.Open != 3594.6 || bar.Close != 3596.6 || bar.High != 3599.59 || bar.Low != 3593.6 || bar.Volume != 4 {
			t.Errorf("mum %+v", ev.Data)
		}
	case <-time.After(time.Second):
		t.Error("mum gelmedi")
	}
}
