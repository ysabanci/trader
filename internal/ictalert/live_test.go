package ictalert

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"trader/internal/market"
)

// TestEventRates counts, on Binance's last thirty days, how many messages each
// event would send a day on each frame — what decides which frames are
// watched. It reads the network, so it runs only when asked:
//
//	ICTALERT_LIVE=1 go test ./internal/ictalert -run TestEventRates -v
func TestEventRates(t *testing.T) {
	if os.Getenv("ICTALERT_LIVE") == "" {
		t.Skip("ICTALERT_LIVE=1 ile çalışır")
	}
	const days = 30
	now := time.Now().UTC()
	for _, iv := range []market.Interval{market.Min15, market.Hour1, market.Hour4} {
		d := iv.Duration()
		n := int(days*24*time.Hour/d) + bars
		cs := binance(t, "BTCUSDT", iv, n)
		ps := binance(t, "ETHUSDT", iv, n)
		cs, ps = closedBy(cs, d, now), closedBy(ps, d, now)
		from := now.Add(-days * 24 * time.Hour)
		count := map[string]int{}
		var last []string
		for _, e := range Read("binance:BTCUSDT", iv, cs, ps, "binance:ETHUSDT", false, now) {
			if e.Known.Before(from) {
				continue
			}
			kind, _, _ := strings.Cut(e.Key, "|")
			count[kind]++
			last = append(last, e.Known.Format("01-02 15:04")+" "+e.Text)
		}
		keys := make([]string, 0, len(count))
		for k := range count {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var line []string
		for _, k := range keys {
			line = append(line, fmt.Sprintf("%s %.1f/gün", k, float64(count[k])/days))
		}
		t.Logf("%s: %s", iv, strings.Join(line, " · "))
		sort.Strings(last)
		for _, l := range last[max(0, len(last)-6):] {
			t.Logf("   %s", l)
		}
	}
}

func binance(t *testing.T, sym string, iv market.Interval, n int) []market.Candle {
	t.Helper()
	var out []market.Candle
	end := time.Now().UnixMilli()
	for len(out) < n {
		url := fmt.Sprintf("https://api.binance.com/api/v3/klines?symbol=%s&interval=%s&limit=1000&endTime=%d", sym, iv, end)
		resp, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		var rows [][]any
		err = json.NewDecoder(resp.Body).Decode(&rows)
		resp.Body.Close()
		if err != nil || len(rows) == 0 {
			break
		}
		page := make([]market.Candle, 0, len(rows))
		for _, r := range rows {
			f := func(i int) float64 { v, _ := strconv.ParseFloat(r[i].(string), 64); return v }
			page = append(page, market.Candle{Time: time.UnixMilli(int64(r[0].(float64))).UTC(), Open: f(1), High: f(2), Low: f(3), Close: f(4), Volume: f(5)})
		}
		out = append(page, out...)
		end = int64(rows[0][0].(float64)) - 1
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return out
}
