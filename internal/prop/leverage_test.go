package prop

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Every row of leverage.txt is of programmes that are offered, says where it was read and
// has numbers an account could have; and every programme but the futures firms' has one
// that answers for each class its firm deals in.
func TestLeverageIsWhole(t *testing.T) {
	offered := map[string][]string{}
	for _, p := range Presets() {
		offered[p.Firm] = append(offered[p.Firm], p.Program)
		if p.Market == "futures" {
			if p.Leverage != nil {
				t.Errorf("%s: vadeli firma kontrat sayar", p.Firm)
			}
			continue
		}
		if p.Leverage == nil {
			t.Errorf("%s %s: kaldıracı yok", p.Firm, p.Program)
			continue
		}
		if p.Markets == nil {
			continue
		}
		for class, has := range p.Markets.Has {
			if _, said := p.Leverage.Of[class]; !said && len(has) > 0 && !(p.Firm == "For Traders" && class == "crypto") {
				t.Errorf("%s %s: %s için oran yok", p.Firm, p.Program, class)
			}
		}
	}

	class := regexp.MustCompile(`^(forex|metals|energy|indices|crypto)$`)
	known := map[string]string{} // an instrument's name, to its class
	for _, at := range listed {
		known[at[1]] = at[0]
	}
	check := func(firm string, of map[string]float64) {
		for name, x := range of {
			_, isListed := known[name]
			pair := len(name) == 6 && strings.ToUpper(name) == name
			coin := of["crypto"] > 0 && strings.ToUpper(name) == name
			if !class.MatchString(name) && !isListed && !pair && !coin {
				t.Errorf("%s: %q diye bir şey yok", firm, name)
			}
			if !(x > 0 && x <= 125) {
				t.Errorf("%s: %s %v", firm, name, x)
			}
		}
	}
	for firm, rows := range leverageRows {
		seen := map[string]bool{}
		for _, r := range rows {
			if !strings.HasPrefix(r.Source, "https://") || r.Read == "" {
				t.Errorf("%s: kaynak yok", firm)
			}
			for _, name := range r.programs {
				if seen[name] || name == "*" && len(rows) > 1 || name != "*" && !slices.Contains(offered[firm], name) {
					t.Errorf("%s %q: iki kez ya da hiç", firm, name)
				}
				seen[name] = true
			}
			check(firm, r.Of)
			for _, w := range r.Where {
				check(firm, w.Of)
				// A class that changes changes for all of it: an instrument with a number of
				// its own would keep the old one.
				for name := range r.Of {
					if _, moved := w.Of[known[name]]; moved && w.Of[name] == 0 {
						t.Errorf("%s: %s eski oranında kalıyor", firm, name)
					}
				}
			}
		}
	}
}

func TestLeverageOfAnAccount(t *testing.T) {
	for _, c := range []struct {
		firm, program string
		funded        bool
		size          float64
		symbol        string
		want          float64
	}{
		{"FTMO", "2-Step", false, 100000, "yahoo:EURUSD=X", 100},
		{"FTMO", "2-Step", false, 100000, "yahoo:USDMXN=X", 66.67},
		{"FTMO", "1-Step", true, 100000, "binance:XAUUSDT", 50},
		{"FTMO", "2-Step", false, 100000, "yahoo:^RUT", 30},
		{"FTMO", "2-Step", false, 100000, "binance:BTCUSDT", 3.33},
		// Lower once funded, and lower again on a large account.
		{"Funded Trader Markets", "2-Step Plus", false, 200000, "yahoo:JPY=X", 100},
		{"Funded Trader Markets", "2-Step Plus", true, 100000, "hyperliquid:XYZ100", 20},
		{"Funded Trader Markets", "2-Step Plus", true, 200000, "hyperliquid:XYZ100", 10},
		{"Funded Trader Markets", "2-Step Plus", true, 200000, "yahoo:GBPUSD=X", 50},
		{"Funded Trader Markets", "2-Step Plus", true, 200000, "binance:ETHUSDT", 5},
		// By size alone.
		{"Crypto Fund Trader", "2 Phases", false, 25000, "binance:BTCUSDT", 5},
		{"Crypto Fund Trader", "2 Phases", false, 50000, "binance:BTCUSDT", 100},
		// Gold apart from silver, one coin from the rest.
		{"Lark Funding", "1-Step", false, 50000, "yahoo:GC=F", 10},
		{"Lark Funding", "1-Step", false, 50000, "yahoo:SI=F", 5},
		{"Breakout", "1-Step Classic", false, 50000, "binance:BTCUSDT", 10},
		{"Breakout", "1-Step Classic", false, 50000, "binance:1000PEPEUSDT", 3},
		{"Breakout", "1-Step Classic", false, 50000, "binance:SOLUSDT", 2},
		{"Maven Trading", "Omo 2-Step", false, 50000, "binance:XAUUSDT", 100},
		{"Maven Trading", "2-Step", false, 50000, "binance:XAUUSDT", 20},
		{"The5ers", "Hyper Growth", false, 10000, "yahoo:CL=F", 1.5},
		{"Top One Trader", "One-Step", true, 50000, "binance:BTCUSDT", 0.3},
	} {
		l := LeverageOf(c.firm, c.program)
		if l == nil {
			t.Errorf("%s %s: yok", c.firm, c.program)
			continue
		}
		if got, ok := LeverageIn(l.At(c.funded, c.size), c.symbol); !ok || got != c.want {
			t.Errorf("%s %s, %v, fonlanmış %v, %s: %v, beklenen %v", c.firm, c.program, c.size, c.funded, c.symbol, got, c.want)
		}
	}
	if LeverageOf("Topstep", "Trading Combine") != nil || LeverageOf("Bilinmeyen", "x") != nil {
		t.Error("olmayan firmanın oranı")
	}
	// A single share is in none of the classes, and what is asked of one account leaves
	// the firm's table alone.
	l := LeverageOf("Top One Trader", "One-Step")
	if _, ok := LeverageIn(l.At(true, 50000), "yahoo:AAPL"); ok {
		t.Error("hissenin oranı yok")
	}
	if got := l.At(false, 50000)["crypto"]; got != 2 {
		t.Errorf("değerlendirmede kripto %v", got)
	}
}
