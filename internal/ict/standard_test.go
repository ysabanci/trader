package ict

import (
	"testing"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

/* ── CISD ──────────────────────────────────────────────────────────────── */

func TestCISDTurnsBothWays(t *testing.T) {
	cs := bars(
		[4]float64{100, 100.5, 99.5, 100},    // 0: a doji delivers nothing
		[4]float64{100, 102, 99.8, 101.8},    // 1: up-run begins, open 100
		[4]float64{101.8, 104, 101.5, 103.8}, // 2
		[4]float64{103.8, 106, 103.5, 105.5}, // 3: the high, 106
		[4]float64{105.5, 105.8, 103, 103.2}, // 4: down, but above 100
		[4]float64{103.2, 103.4, 99, 99.5},   // 5: closes under 100 — bearish CISD
		[4]float64{99.5, 99.7, 98, 98.2},     // 6
		[4]float64{98.2, 98.5, 97, 97.5},     // 7: the low; the down-run opened at 105.5 (bar 4)
		[4]float64{97.5, 106, 97.4, 105.8},   // 8: closes over 105.5 — bullish CISD
	)
	got := FindCISD(cs)
	if len(got) != 2 {
		t.Fatalf("want a bearish then a bullish CISD, got %+v", got)
	}
	b := got[0]
	if b.Dir != Down || b.Level != 100 || b.From != at(1) || b.Extreme != 106 || b.ExtremeAt != at(3) || b.At != at(5) {
		t.Errorf("bearish CISD: %+v", b)
	}
	u := got[1]
	if u.Dir != Up || u.Level != 105.5 || u.From != at(4) || u.Extreme != 97 || u.ExtremeAt != at(7) || u.At != at(8) {
		t.Errorf("bullish CISD: %+v", u)
	}
}

func TestCISDWickHighUsesTheRunBefore(t *testing.T) {
	cs := bars(
		[4]float64{100, 100.5, 99.5, 100},
		[4]float64{100, 103, 99.9, 102.8},  // 1: up, open 100
		[4]float64{102.8, 108, 101.5, 102}, // 2: the high on a wick, closes down
		[4]float64{102, 102.2, 99.5, 99.6}, // 3: under 100
	)
	got := FindCISD(cs)
	if len(got) != 1 || got[0].Dir != Down || got[0].Level != 100 || got[0].ExtremeAt != at(2) {
		t.Fatalf("the up-run into the wick began at 100: %+v", got)
	}
}

func TestCISDNoRepaint(t *testing.T) {
	for seed := int64(1); seed <= 4; seed++ {
		cs := walk(700, seed)
		full := FindCISD(cs)
		if len(full) < 10 {
			t.Fatalf("seed %d: a random walk should turn often, got %d", seed, len(full))
		}
		for k := 20; k <= len(cs); k += 41 {
			part := FindCISD(cs[:k])
			if len(part) > len(full) {
				t.Fatalf("seed %d k %d: more in the part than the whole", seed, k)
			}
			for i, c := range part {
				if full[i] != c {
					t.Fatalf("seed %d k %d: CISD %d rewritten: %+v vs %+v", seed, k, i, c, full[i])
				}
			}
			for i := 1; i < len(part); i++ {
				if part[i].Dir == part[i-1].Dir {
					t.Fatalf("seed %d: two %s CISDs in a row", seed, part[i].Dir)
				}
			}
		}
	}
}

/* ── the forming candle ────────────────────────────────────────────────── */

func dayHTF(i int, o, h, l, c float64) HTF {
	ts := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i)
	return HTF{Candle: market.Candle{Time: ts, Open: o, High: h, Low: l, Close: c}, End: ts.Add(24 * time.Hour)}
}

func TestPendingBreakAndCRT(t *testing.T) {
	closed := []HTF{
		dayHTF(0, 100, 101, 99, 100),
		dayHTF(1, 100, 110, 99, 105), // swing high, HTF swing 1
		dayHTF(2, 105, 103, 98, 100),
	}
	res := FindHTF(closed, "1d", Options{HTFSwing: 1})
	if res.Above == nil || res.Above.Price != 110 {
		t.Fatalf("110 is the next break up: %+v", res.Above)
	}
	up := dayHTF(3, 100, 112, 99, 111)
	p := Pending(res, closed, &up, "1d", Defaults)
	if p == nil || p.Break == nil || p.Break.Dir != Up || p.Break.Price != 110 || p.Break.At != up.Time.Unix() {
		t.Fatalf("closing at 111 would break 110: %+v", p)
	}
	if p.End != up.End.Unix() {
		t.Errorf("the candidate is decided at the day's close: %+v", p)
	}
	sweep := dayHTF(3, 100, 104, 99, 101)
	p = Pending(res, closed, &sweep, "1d", Defaults)
	if p.Break != nil || p.CRT == nil || p.CRT.Dir != Down || p.CRT.State != "forming" || p.CRT.Target != 98 {
		t.Fatalf("a run over 103 back inside is a forming bearish CRT: %+v", p)
	}
	if Pending(res, closed, nil, "1d", Defaults) != nil {
		t.Error("nothing forming, nothing pending")
	}
}

/* ── direction ─────────────────────────────────────────────────────────── */

func TestDealingRangeStretchesToNewExtremes(t *testing.T) {
	res := Result{High: &Point{Price: 110, At: 100}, Low: &Point{Price: 90, At: 50}}
	cs := []market.Candle{
		{Time: time.Unix(60, 0), High: 105, Low: 92},
		{Time: time.Unix(120, 0), High: 118, Low: 101}, // a new high after the swing high
	}
	d := DealingRange(res, cs)
	if d.High != 118 || d.HighAt != 120 || d.Low != 90 || d.EQ != 104 {
		t.Fatalf("range 90–118, EQ 104: %+v", d)
	}
	if p := d.Position(97); p != 0.25 {
		t.Errorf("97 sits a quarter up the range, in discount: %v", p)
	}
	if DealingRange(Result{High: res.High}, cs) != nil {
		t.Error("no range before both swings exist")
	}
}

func TestMidnightOpen(t *testing.T) {
	// October: New York midnight is 04:00 UTC.
	h1 := hourly(utcT("2026-10-20T00:00:00Z"), utcT("2026-10-20T12:00:00Z"), func(ts time.Time) (o, h, l, c float64) {
		v := float64(ts.Hour())
		return 100 + v, 101 + v, 99 + v, 100 + v
	})
	o := MidnightOpen(h1, utcT("2026-10-20T11:00:00Z"), keylevels.UTC)
	if o == nil || o.Price != 104 || o.At != utcT("2026-10-20T04:00:00Z").Unix() {
		t.Fatalf("the 04:00 UTC bar opens New York's day: %+v", o)
	}
	// Before today's midnight, it is yesterday's.
	if o := MidnightOpen(h1, utcT("2026-10-20T03:00:00Z"), keylevels.UTC); o != nil {
		t.Fatalf("yesterday's midnight is not in these bars: %+v", o)
	}
	// An FX weekend: Saturday has no midnight bar, Friday's is used.
	fri := hourly(utcT("2026-10-23T03:00:00Z"), utcT("2026-10-23T21:00:00Z"), flatHour)
	if o := MidnightOpen(fri, utcT("2026-10-24T15:00:00Z"), keylevels.NY17); o == nil || o.At != utcT("2026-10-23T04:00:00Z").Unix() {
		t.Fatalf("Saturday reads Friday's midnight: %+v", o)
	}
	// Gold's token trades the weekend; gold does not, so Saturday's midnight
	// bar is not the day's open — on the crypto clock it is.
	gold := hourly(utcT("2026-10-23T03:00:00Z"), utcT("2026-10-24T12:00:00Z"), flatHour)
	if o := MidnightOpen(gold, utcT("2026-10-24T11:00:00Z"), keylevels.NY17); o == nil || o.At != utcT("2026-10-23T04:00:00Z").Unix() {
		t.Fatalf("PAXG on Saturday reads Friday's midnight: %+v", o)
	}
	if o := MidnightOpen(gold, utcT("2026-10-24T11:00:00Z"), keylevels.UTC); o == nil || o.At != utcT("2026-10-24T04:00:00Z").Unix() {
		t.Fatalf("BTC on Saturday reads Saturday's: %+v", o)
	}
}

func TestLookbacks(t *testing.T) {
	var days []HTF
	for i := range 45 {
		v := float64(i)
		days = append(days, dayHTF(i, 100, 110+v, 90-v, 100))
	}
	got := Lookbacks(days)
	if len(got) != 2 || got[0].Days != 20 || got[1].Days != 40 {
		t.Fatalf("20 and 40 fit in 45 days, 60 does not: %+v", got)
	}
	if got[0].High != 154 || got[0].Low != 46 || got[0].HighAt != days[44].Time.Unix() {
		t.Errorf("the 20-day extremes are the last day's here: %+v", got[0])
	}
}

func TestNearest(t *testing.T) {
	levels := []Draw{
		{Price: 120, Label: "PWH", Side: "bsl"}, {Price: 105, Label: "1h BSL", Side: "bsl"}, {Price: 105.05, Label: "PDH", Side: "bsl"},
		{Price: 95, Label: "PDL", Side: "ssl"}, {Price: 110, Label: "IPDA 20 tepe", Side: "bsl"},
		{Price: 103, Label: "PWL", Side: "ssl"}, // a low above price was broken: no draw for longs
	}
	got := Nearest(Up, 100, levels, 0.1, 2)
	if len(got) != 2 || got[0].Price != 105 || got[0].Label != "1h BSL · PDH" || got[1].Price != 110 {
		t.Fatalf("nearest highs above, equal levels folded: %+v", got)
	}
	if got := Nearest(Down, 100, levels, 0.1, 3); len(got) != 1 || got[0].Label != "PDL" {
		t.Fatalf("only PDL is a low below: %+v", got)
	}
}

func TestUntaken(t *testing.T) {
	cs := []market.Candle{
		{Time: time.Unix(100, 0), High: 106, Low: 99},
		{Time: time.Unix(200, 0), High: 104, Low: 98},
	}
	levels := []Draw{
		{Price: 105, Label: "PDH", Side: "bsl", From: 50},   // the bar at 100 traded over it
		{Price: 105, Label: "late", Side: "bsl", From: 150}, // only the bar at 200 counts, and it did not
		{Price: 98.5, Label: "PDL", Side: "ssl", From: 150},
		{Price: 101, Label: "aralık tepesi", Side: "bsl"}, // an extreme by construction is never checked
	}
	got := Untaken(levels, cs)
	if len(got) != 2 || got[0].Label != "late" || got[1].Label != "aralık tepesi" {
		t.Fatalf("PDH and PDL were taken since they formed: %+v", got)
	}
}

/* ── entries ───────────────────────────────────────────────────────────── */

func TestClassifyPlacesByWhatWasKnown(t *testing.T) {
	// 2026-10-20 is a Tuesday; 14:00 UTC is 10:00 New York, inside NY AM.
	known := utcT("2026-10-20T14:00:00Z").Unix()
	setup := Result{Gaps: []Gap{{Dir: Up, Top: 105, Bottom: 104, Known: known, State: "open"}}}
	zones := Zones(setup, "1h", nil)
	before := CISD{Dir: Up, Extreme: 104.5, At: known - 1800}
	after := CISD{Dir: Up, Extreme: 104.5, At: known + 900}
	away := CISD{Dir: Down, Extreme: 120, At: known + 900}
	cisd := []CISD{before, after, away}
	Classify(&Result{}, cisd, nil, nil, 5*time.Minute, zones, 0.25, Up, true)
	if cisd[0].Tag.Zone != "" {
		t.Errorf("the gap was not known yet: %+v", cisd[0].Tag)
	}
	if cisd[1].Tag.Zone != "1h FVG" || cisd[1].Tag.KZ != "NY AM" || cisd[1].Tag.Align != "with" {
		t.Errorf("at the 1h gap, in NY AM, with the bias: %+v", cisd[1].Tag)
	}
	if cisd[2].Tag.Zone != "" || cisd[2].Tag.Align != "against" {
		t.Errorf("far from any zone, against the bias: %+v", cisd[2].Tag)
	}
	// Without killzones (a four-hour chart) and without a bias, neither is said.
	Classify(&Result{}, cisd, nil, nil, 4*time.Hour, zones, 0.25, "", false)
	if cisd[1].Tag.KZ != "" || cisd[1].Tag.Align != "" || cisd[1].Tag.Zone != "1h FVG" {
		t.Errorf("zone only: %+v", cisd[1].Tag)
	}
}

func TestKillzone(t *testing.T) {
	cases := map[string]string{
		"2026-10-20T07:00:00Z": "Londra", // 03:00 NY
		"2026-10-20T16:30:00Z": "",       // 12:30 NY, lunch
		"2026-10-20T18:00:00Z": "NY PM",  // 14:00 NY
		"2026-10-21T01:00:00Z": "Asya",   // 21:00 NY
	}
	for ts, want := range cases {
		if got := Killzone(utcT(ts)); got != want {
			t.Errorf("Killzone(%s) = %q, want %q", ts, got, want)
		}
	}
}

func TestZonesFromCRTAndPools(t *testing.T) {
	setup := Result{Pools: []Pool{{Side: "ssl", Price: 90, Points: []int64{10, 20}, Known: 30, TakenAt: 3600}}}
	crt := []Range{
		{Dir: Up, Frame: "4h", High: 110, Low: 100, Sweep: 97, End: 500, State: "open"},
		{Dir: Down, Frame: "4h", High: 110, Low: 100, Sweep: 112, End: 900, State: "forming"},
	}
	zs := Zones(setup, "1h", crt)
	if len(zs) != 2 {
		t.Fatalf("a forming CRT is no zone yet: %+v", zs)
	}
	if zs[0].Label != "4h CRT" || zs[0].Bottom != 97 || zs[0].Top != 100 || zs[0].From != 500 {
		t.Errorf("the CRT's sweep below the range, from its close: %+v", zs[0])
	}
	if zs[1].Label != "1h EQL" || zs[1].To != 3600+7200 {
		t.Errorf("equal lows stand until a frame candle after they were taken: %+v", zs[1])
	}
}
