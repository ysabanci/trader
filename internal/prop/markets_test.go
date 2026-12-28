package prop

import "testing"

// What a firm has not is refused, and only that: a firm that says nothing refuses
// nothing.
func TestAFirmsMarkets(t *testing.T) {
	for _, c := range []struct{ firm, symbol, want string }{
		{"Breakout", "yahoo:EURUSD=X", "forex"},
		{"Breakout", "yahoo:USDJPY=X", "forex"},
		{"Breakout", "binance:BTCUSDT", ""},
		{"Breakout", "binancef:XAUUSDT", ""},
		{"Breakout", "binancef:XPTUSDT", "bu sembol"},
		{"Breakout", "hl:XYZ100", ""},
		{"Breakout", "yahoo:^GDAXI", "bu sembol"},
		{"Breakout", "yahoo:AAPL", ""}, // it has some shares
		{"Breakout", "binancef:COPPERUSDT", ""},
		{"Mubite", "hl:SP500", "endeks"},
		{"Alpha Capital", "binancef:COPPERUSDT", ""},
		{"HyroTrader", "yahoo:EURUSD=X", "forex"},
		{"HyroTrader", "binancef:XAUUSDT", ""},
		{"Mubite", "binancef:XAUUSDT", "metal"},
		{"Mubite", "binance:ETHUSDT", ""},
		{"Fintokei", "binance:BTCUSDT", "kripto"},
		{"Fintokei", "yahoo:EURUSD=X", ""},
		{"FTMO", "binance:BTCUSDT", ""},
		{"FTMO", "yahoo:EURUSD=X", ""},
		{"Kendi kurallarım", "yahoo:EURUSD=X", ""},
	} {
		if got := MarketsFor(&Profile{Firm: c.firm}).Lacks(c.symbol); got != c.want {
			t.Errorf("%s, %s: %q, %q bekleniyordu", c.firm, c.symbol, got, c.want)
		}
	}
	if got := MarketsFor(nil).Lacks("yahoo:EURUSD=X"); got != "" {
		t.Errorf("serbest demo: %q", got)
	}
}

// Every firm named is one the panel offers, by the classes there are, and is not
// charged for a class it has not.
func TestTheMarketsAreOfFirmsThereAre(t *testing.T) {
	firms := map[string]Markets{}
	for _, p := range Presets() {
		firms[p.Firm] = p.Markets
	}
	for firm, m := range markets {
		if got, ok := firms[firm]; !ok || got == nil {
			t.Errorf("%s programların arasında yok ya da piyasaları yazılmamış", firm)
		}
		c := costs[firm]
		for name, cost := range map[string]Cost{"forex": c.Forex, "metals": c.Metals, "energy": c.Energy, "indices": c.Indices, "crypto": c.Crypto} {
			if _, has := m[name]; !has && cost != (Cost{}) {
				t.Errorf("%s: %s yok ama komisyonu var", firm, name)
			}
		}
		for name := range m {
			switch name {
			case "forex", "metals", "energy", "indices", "crypto":
			default:
				t.Errorf("%s: %q diye bir piyasa yok", firm, name)
			}
		}
	}
}
