package notify

import "testing"

func TestPrice(t *testing.T) {
	for _, c := range []struct {
		in   float64
		want string
	}{
		{78300, "78.3K"}, {80275.48, "80.3K"}, {125000, "125.0K"},
		{2342.5, "2342.50"}, {96.54, "96.540"}, {1.12345, "1.12345"},
	} {
		if got := Price(c.in); got != c.want {
			t.Errorf("Price(%v) = %q, %q bekleniyordu", c.in, got, c.want)
		}
	}
}

func TestSymbol(t *testing.T) {
	for in, want := range map[string]string{
		"binance:BTCUSDT": "BTC", "yahoo:EURUSD=X": "EURUSD", "yahoo:^NDX": "^NDX", "USDT": "USDT",
	} {
		if got := Symbol(in); got != want {
			t.Errorf("Symbol(%q) = %q, %q bekleniyordu", in, got, want)
		}
	}
}
