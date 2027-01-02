package prop

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// known is what is known of one firm, by kind.
func known(t *testing.T, firm string, change ...func(*Preset)) map[string]Fact {
	t.Helper()
	var list []Preset
	for _, p := range Presets() {
		if p.Firm == firm {
			for _, c := range change {
				c(&p)
			}
			list = append(list, p)
		}
	}
	if len(list) == 0 {
		t.Fatalf("firma yok: %s", firm)
	}
	out := map[string]Fact{}
	for _, f := range Facts(list) {
		out[f.Kind] = f
	}
	return out
}

// Every firm is looked at for every kind, on a page and a day, and what was not found
// whole says so: in words of its own or in the note beside the value.
func TestEveryKindIsLookedFor(t *testing.T) {
	notes := map[string]func(Preset) string{
		"costs":    func(p Preset) string { return p.Costs.Note },
		"leverage": func(p Preset) string { return p.Leverage.Note },
		"swap":     func(p Preset) string { return p.Swap.Note },
	}
	prints := map[string]string{}
	for _, firm := range Firms() {
		var list []Preset
		for _, p := range Presets() {
			if p.Firm == firm.Name {
				list = append(list, p)
			}
		}
		facts := Facts(list)
		for i, f := range facts {
			at := firm.Name + " " + f.Kind
			if f.Kind != Kinds[i] || !slices.Contains(grades[1:], f.State) {
				t.Errorf("%s: %+v", at, f)
			}
			if day, err := time.Parse(time.DateOnly, f.Read); err != nil || day.Year() < 2026 {
				t.Errorf("%s: %q günü", at, f.Read)
			}
			if len(f.Pages) == 0 || slices.ContainsFunc(f.Pages, func(u string) bool { return !strings.HasPrefix(u, "https://") }) {
				t.Errorf("%s: sayfaları %q", at, f.Pages)
			}
			told := f.Why != "" || notes[f.Kind] != nil && slices.ContainsFunc(list, func(p Preset) bool { return notes[f.Kind](p) != "" })
			if f.State != Found && !told {
				t.Errorf("%s: %s ama nedeni yok", at, f.State)
			}
			if f.State == Found && f.Why != "" {
				t.Errorf("%s: bulundu ama %q", at, f.Why)
			}
			if was := prints[f.Print]; was != "" && strings.Fields(was)[0] == firm.Name {
				t.Errorf("%s ile %s aynı izi taşıyor", was, at)
			}
			prints[f.Print] = at
		}
		if len(facts) != len(Kinds) {
			t.Errorf("%s: %d bilgi", firm.Name, len(facts))
		}
	}
	for _, pages := range []map[string]string{resetPages, swapPages} {
		for firm := range pages {
			if !slices.ContainsFunc(Firms(), func(f Firm) bool { return f.Name == firm }) {
				t.Errorf("%s: böyle bir firma yok", firm)
			}
		}
	}
	for firm := range swapPages {
		if swapTablePages[firm] != "" {
			t.Errorf("%s: gecelik sayfası iki yerde", firm)
		}
	}
}

func TestWhatIsFoundOfAFirm(t *testing.T) {
	for _, c := range []struct{ firm, kind, state, why string }{
		{"FTMO", "rules", Found, ""},
		{"FTMO", "swap", Found, ""},
		{"Breakout", "rules", Partly, "arama motorundaki"},
		{"HyroTrader", "fees", Missing, "ödeme sayfasında"},
		{"FundingPips", "fees", Partly, ": Ücretini yalnız"}, // one of its programmes alone
		{"QT Funded", "reset", Missing, "varsayılıyor"},
		{"Goat Funded Trader", "reset", Found, ""},
		{"Maven Trading", "markets", Missing, "geri çevrilmiyor"},
		{"Lark Funding", "markets", Partly, "enerji"},
		{"Atlas Funded", "costs", Partly, "inceleyen sitelerden"},
		{"FXIFY", "costs", Partly, ""}, // its note tells of the indices
		{"ThinkCapital", "costs", Found, ""},
		{"Topstep", "costs", NoNeed, ""},
		{"Topstep", "leverage", NoNeed, "kontrat"},
		{"QT Funded", "leverage", Partly, ""},
		{"Mubite", "swap", Missing, "kesilmiyor"},
		{"The5ers", "swap", Partly, "FTMO'nun"},
		{"Ment Funding", "swap", Partly, ""},
		{"IC Funded", "payout", Partly, "%80"},
		{"Apex", "payout", Partly, "inceleyen sitelerden"},
	} {
		if f := known(t, c.firm)[c.kind]; f.State != c.state || !strings.Contains(f.Why, c.why) || c.why == "" && f.Why != "" {
			t.Errorf("%s %s: %s %q, istenen %s %q", c.firm, c.kind, f.State, f.Why, c.state, c.why)
		}
	}
	if f := known(t, "FTMO", func(p *Preset) { p.Changed = true }); f["rules"].State != Partly || f["fees"].State != Partly || f["reset"].State != Found {
		t.Errorf("sayfası değişen firma: %+v", f)
	}
}

// A mark made by hand is on a value: another value has another print, and a new note or
// a new day of reading the same one has not.
func TestAPrintIsTheValues(t *testing.T) {
	was := known(t, "FTMO")
	again := known(t, "FTMO", func(p *Preset) {
		p.Read, p.Checked, p.Rules.Note = "2030-01-01", "2030-01-02", "başka"
		costs, swap, leverage, payout := *p.Costs, *p.Swap, *p.Leverage, *p.Payout
		costs.Note, swap.Note, swap.Read, leverage.Note, payout.Note, payout.Read = "x", "x", "2030-01-01", "x", "x", "2030-01-01"
		p.Costs, p.Swap, p.Leverage, p.Payout = &costs, &swap, &leverage, &payout
	})
	for _, kind := range Kinds {
		if was[kind].Print != again[kind].Print {
			t.Errorf("%s: not ya da gün izi değiştirdi", kind)
		}
	}
	for kind, change := range map[string]func(*Preset){
		"rules":    func(p *Preset) { p.Rules.BestDaySharePct = 33 },
		"fees":     func(p *Preset) { p.Sizes = slices.Clone(p.Sizes); p.Sizes[0].Fee++ },
		"reset":    func(p *Preset) { p.Rules.ResetMinute = 5 },
		"markets":  func(p *Preset) { p.Markets = nil },
		"costs":    func(p *Preset) { c := *p.Costs; c.Forex.Lot++; p.Costs = &c },
		"leverage": func(p *Preset) { p.Leverage = nil },
		"swap":     func(p *Preset) { s := *p.Swap; s.SellsFree = true; p.Swap = &s },
		"payout":   func(p *Preset) { q := *p.Payout; q.SharePct = 1; p.Payout = &q },
	} {
		now := known(t, "FTMO", change)
		for _, k := range Kinds {
			if changed := now[k].Print != was[k].Print; changed != (k == kind) {
				t.Errorf("%s değişince %s izi: değişti %v", kind, k, changed)
			}
		}
	}
}
