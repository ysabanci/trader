package notify

import (
	"strconv"
	"strings"
)

// Price writes a price as a message does: from ten thousand up in thousands
// with one place (78.3K), which is what a phone needs to be read at a glance;
// below that, to the precision its size calls for — five places for a
// currency pair, two for a coin in the thousands.
func Price(p float64) string {
	switch {
	case p >= 10000:
		return strconv.FormatFloat(p/1000, 'f', 1, 64) + "K"
	case p >= 1000:
		return strconv.FormatFloat(p, 'f', 2, 64)
	case p >= 10:
		return strconv.FormatFloat(p, 'f', 3, 64)
	default:
		return strconv.FormatFloat(p, 'f', 5, 64)
	}
}

// Symbol is how a symbol is written in a message: no provider prefix, no
// Yahoo currency suffix, no USDT a reader takes for granted — BTC, not
// binance:BTCUSDT.
func Symbol(s string) string {
	if _, rest, ok := strings.Cut(s, ":"); ok {
		s = rest
	}
	s = strings.TrimSuffix(s, "=X")
	if t := strings.TrimSuffix(s, "USDT"); t != "" {
		s = t
	}
	return s
}
