package bot

import (
	"strconv"
	"strings"

	"trader/internal/market"
)

// Intervals are the timeframes a command takes, as the panel offers them.
var Intervals = []market.Interval{
	market.Min1, market.Min5, market.Min15, market.Min30,
	market.Hour1, market.Hour4, market.Day1, market.Week1,
}

// ParseInterval reads a timeframe the ways traders write one: 5m, 5dk, 15
// (minutes, as TradingView takes a bare number), 1h, 4s or 4sa (saat), 240,
// 1d, 1g, d, 1w, w. A Turkish "s" is an hour here, never a second: nobody
// asks a bot for a one-second chart.
func ParseInterval(word string) (market.Interval, bool) {
	w := Fold(strings.TrimSpace(word))
	unit := strings.TrimLeft(w, "0123456789")
	num := w[:len(w)-len(unit)]
	n := 1
	if num != "" {
		v, err := strconv.Atoi(num)
		if err != nil || v <= 0 {
			return "", false
		}
		n = v
	} else if unit == "" {
		return "", false
	}
	var minutes int
	switch unit {
	case "", "m", "dk", "min":
		minutes = n
	case "h", "s", "sa", "saat":
		minutes = n * 60
	case "d", "g", "gun":
		minutes = n * 60 * 24
	case "w", "hf", "hafta":
		minutes = n * 60 * 24 * 7
	default:
		return "", false
	}
	for _, iv := range Intervals {
		if int(iv.Duration().Minutes()) == minutes {
			return iv, true
		}
	}
	return "", false
}

// IntervalList is the timeframes, written for a usage line.
func IntervalList() string {
	s := make([]string, len(Intervals))
	for i, iv := range Intervals {
		s[i] = string(iv)
	}
	return strings.Join(s, ", ")
}

// SplitSymbolInterval takes a command's words as a symbol and an optional
// timeframe in either order — "btc 5m" and "5m btc" alike. Whatever is left
// that is not a timeframe is the symbol, joined back with nothing between
// ("btc usdt" is BTCUSDT).
func SplitSymbolInterval(args []string) (symbol string, iv market.Interval, err error) {
	var rest []string
	for _, a := range args {
		if v, ok := ParseInterval(a); ok && iv == "" {
			iv = v
			continue
		}
		rest = append(rest, a)
	}
	if len(rest) == 0 {
		return "", "", Usagef("Hangi sembol? Ör. btc, eth, xauusd, us500.")
	}
	if len(rest) > 2 {
		return "", "", Usagef("“%s” okunamadı: önce sembol, sonra isteğe bağlı periyot (%s).", strings.Join(args, " "), IntervalList())
	}
	return strings.Join(rest, ""), iv, nil
}
