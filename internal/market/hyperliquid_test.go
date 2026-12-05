package market

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestHyperliquid: candles are asked of the xyz market by name, the bar's
// time is its open ("t", not the close "T"), the window is [start, end), a
// quote is the market's mid, and no bare symbol is claimed.
func TestHyperliquid(t *testing.T) {
	var bodies []map[string]any
	mids := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/info" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		switch body["type"] {
		case "candleSnapshot":
			w.Write([]byte(`[
				{"t":1796342400000,"T":1796342459999,"s":"xyz:SP500","i":"1m","o":"7240.1","c":"7241.0","h":"7242.5","l":"7239.9","v":"12.5","n":40},
				{"t":1796342460000,"T":1796342519999,"s":"xyz:SP500","i":"1m","o":"7241.0","c":"7243.2","h":"7243.4","l":"7240.8","v":"8.1","n":31},
				{"t":1796342520000,"T":1796342579999,"s":"xyz:SP500","i":"1m","o":"7243.2","c":"7244.0","h":"7244.1","l":"7243.0","v":"5.0","n":12}]`))
		case "allMids":
			mids++
			w.Write([]byte(`{"xyz:SP500":"7244.05","xyz:XYZ100":"26638.5"}`))
		}
	}))
	defer srv.Close()

	h := NewHyperliquid(srv.Client())
	h.base = srv.URL
	if h.Name() != "hl" || h.Supports("SP500") {
		t.Fatalf("ad %q ya da çıplak sembol sahiplenildi", h.Name())
	}

	start := time.UnixMilli(1796342400000).UTC()
	cs, err := h.Candles(context.Background(), "sp500", Min1, start, start.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 || !cs[0].Time.Equal(start) || cs[1].Close != 7243.2 || cs[0].High != 7242.5 || cs[0].Volume != 12.5 {
		t.Fatalf("mumlar yanlış okundu: %+v", cs)
	}
	req := bodies[0]["req"].(map[string]any)
	if bodies[0]["type"] != "candleSnapshot" || req["coin"] != "xyz:SP500" || req["interval"] != "1m" ||
		int64(req["startTime"].(float64)) != start.UnixMilli() {
		t.Fatalf("istek yanlış: %v", bodies[0])
	}
	if _, err := h.Candles(context.Background(), "SP500", Sec1, start, start.Add(time.Minute)); err == nil {
		t.Fatal("bir saniyelik periyot kabul edildi")
	}

	q, err := h.Quote(context.Background(), "SP500")
	if err != nil || q.Price != 7244.05 || q.Open != 0 || q.Time.IsZero() {
		t.Fatalf("fiyat %+v, hata %v", q, err)
	}
	if q2, err := h.Quote(context.Background(), "XYZ100"); err != nil || q2.Price != 26638.5 {
		t.Fatalf("ikinci fiyat %+v, hata %v", q2, err)
	}
	if mids != 1 {
		t.Fatalf("aynı tur için allMids %d kez soruldu", mids)
	}
	if _, err := h.Quote(context.Background(), "EUR50"); err == nil {
		t.Fatal("olmayan piyasaya fiyat verildi")
	}
}
