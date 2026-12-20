package live

import (
	"testing"
	"time"
)

// Over the broker's weekend gold's chart stands still while its perpetual
// trades on: the quote has to say so. Crypto has no weekend.
func TestQuoteSaysTheMarketIsShut(t *testing.T) {
	saturday := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	sundayNight := time.Date(2026, 12, 20, 22, 30, 0, 0, time.UTC) // 17:30 New York
	for _, c := range []struct {
		symbol string
		at     time.Time
		want   bool
	}{
		{"binancef:XAUUSDT", saturday, true},
		{"yahoo:EURUSD=X", saturday, true},
		{"hl:SP500", saturday, true},
		{"binance:BTCUSDT", saturday, false},
		{"binancef:XAUUSDT", sundayNight, false},
		{"binancef:XAUUSDT", saturday.AddDate(0, 0, -2), false},
	} {
		if got := shut(c.symbol, c.at); got != c.want {
			t.Errorf("%s %s: %v", c.symbol, c.at, got)
		}
	}
}
