package prop

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// What a firm has not is refused, and only that: one whose list is long says no by name,
// one that says nothing of a class refuses nothing of it.
func TestAFirmsMarkets(t *testing.T) {
	for _, c := range []struct{ firm, symbol, want string }{
		{"Breakout", "yahoo:EURUSD=X", "forex"},
		{"Breakout", "yahoo:JPY=X", "forex"},
		{"Breakout", "binance:BTCUSDT", ""},
		{"Breakout", "binancef:XAUUSDT", ""},
		{"Breakout", "binancef:COPPERUSDT", ""},
		{"Breakout", "binancef:XPTUSDT", "XPTUSD"},
		{"Breakout", "hl:XYZ100", ""},
		{"Breakout", "yahoo:^GDAXI", "GER40"},
		{"Breakout", "yahoo:AAPL", ""}, // a share: no list of them is kept
		{"HyroTrader", "yahoo:EURUSD=X", "forex"},
		{"HyroTrader", "binancef:XAUUSDT", ""},
		{"Mubite", "yahoo:EURUSD=X", "forex"},
		{"Mubite", "binancef:XAUUSDT", ""},
		{"Mubite", "hl:SP500", ""}, // it says nothing of indices
		{"FXIFY", "binance:BTCUSDT", "kripto"},
		{"FXIFY", "yahoo:USDTRY=X", ""},
		{"Alpha Capital", "binance:BTCUSDT", "kripto"},
		{"Alpha Capital", "binancef:NATGASUSDT", "NATGAS"},
		{"Fintokei", "binance:BTCUSDT", ""},
		{"Fintokei", "binance:SUIUSDT", "SUI"},
		{"FTMO", "yahoo:EURUSD=X", ""},
		{"FTMO", "yahoo:USDTRY=X", "USDTRY"},
		{"FTMO", "yahoo:^XU100.IS", "TR100"},
		{"FTMO", "binance:PAXGUSDT", ""}, // gold by another name
		{"Top One Trader", "binancef:CLUSDT", "enerji"},
		{"Topstep", "yahoo:EURUSD=X", ""}, // 6E
		{"Topstep", "yahoo:EURGBP=X", "EURGBP"},
		{"FundedNext", "yahoo:USDTRY=X", ""},
		{"Apex", "yahoo:EURGBP=X", ""},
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

// The table names firms the panel offers, with their page, in the names the panel's own
// instruments have at a broker's, and none is charged for a class it has not.
func TestTheTableOfMarkets(t *testing.T) {
	offered := map[string]*Markets{}
	for _, p := range Presets() {
		offered[p.Firm] = p.Markets
	}
	if len(markets) < 40 {
		t.Errorf("%d firma", len(markets))
	}
	pair, coin := regexp.MustCompile(`^[A-Z]{6}$`), regexp.MustCompile(`^[A-Z0-9]{1,9}$`)
	names := map[string][]string{"metals": {"XPDUSD"}, "energy": {}, "indices": {}} // palladium is on their lists, not on ours
	for _, at := range listed {
		names[at[0]] = append(names[at[0]], at[1])
	}
	for firm, m := range markets {
		if got, ok := offered[firm]; !ok || got != m {
			t.Errorf("%s programların arasında yok", firm)
		}
		if !strings.HasPrefix(m.Page, "https://") {
			t.Errorf("%s: sayfası yazılmamış", firm)
		}
		c := costs[firm]
		for class, cost := range map[string]Cost{"forex": c.Forex, "metals": c.Metals, "energy": c.Energy, "indices": c.Indices, "crypto": c.Crypto} {
			if has, said := m.Has[class]; said && len(has) == 0 && cost != (Cost{}) {
				t.Errorf("%s: %s yok ama komisyonu var", firm, class)
			}
		}
		for class, has := range m.Has {
			for i, n := range has {
				ok := n == Every && len(has) == 1
				switch class {
				case "forex":
					ok = ok || pair.MatchString(n)
				case "crypto":
					ok = ok || coin.MatchString(n)
				default:
					ok = ok || slices.Contains(names[class], n)
				}
				if !ok || slices.Contains(has[:i], n) {
					t.Errorf("%s, %s: %q", firm, class, n)
				}
			}
		}
	}
}
