package ict

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

// TestBlind is the blind walk. It jumps to a random moment, sees only the
// bars closed by then, and lets time run bar by bar: at every close it reads
// the last 2000 bars exactly as the live chart does, and takes the
// formations that appear at that close — at most three a jump — following
// each on the bars after it to its outcome. Then it jumps again, until each
// symbol has its trades. A formation is taken at the close it first appears
// at, from what was on screen then; nothing later can change it.
//
//	ICTBLIND=<dir> go test ./internal/ict -run TestBlind -v -timeout 120m
//
// <dir> holds <SYM>-5m-*.json (chunks of /api/candles) and <SYM>-1h.json.
// ICTBLIND_SYMBOLS, ICTBLIND_N (trades a symbol, 100), ICTBLIND_SEED,
// ICTBLIND_FROM (a date: trades open from it on), ICTBLIND_MODEL: "eski"
// for models A and B as found (default), "kalifiye"
// for A through the measured filter.
func TestBlind(t *testing.T) {
	dir := os.Getenv("ICTBLIND")
	if dir == "" {
		t.Skip("ICTBLIND yok")
	}
	n, _ := strconv.Atoi(envOr("ICTBLIND_N", "100"))
	seed, _ := strconv.ParseInt(envOr("ICTBLIND_SEED", "20261026"), 10, 64)
	model := envOr("ICTBLIND_MODEL", "eski")
	for _, sym := range strings.Fields(envOr("ICTBLIND_SYMBOLS", "BTCUSDT EURUSDT PAXGUSDT")) {
		cs, err := loadChunks(filepath.Join(dir, sym+"-5m-*.json"))
		if err != nil || len(cs) < 5000 {
			t.Logf("%s: %v (%d bar)", sym, err, len(cs))
			continue
		}
		h1, err := loadLab(filepath.Join(dir, sym+"-1h.json"))
		if err != nil {
			t.Logf("%s 1h: %v", sym, err)
			continue
		}
		start := time.Now()
		signals := liveSignals(cs, h1, sym, model)
		trades, taken, jumps := blindWalk(signals, len(cs), n, seed)
		report(t, sym, model, cs, signals, trades, taken, jumps, time.Since(start))
	}
}

// signal is a formation as the walk met it: the step it appeared at and the
// trade it became.
type signal struct {
	step  int
	setup Setup
}

// liveSignals reads every close of the series as the live chart would, with
// the production reader (LiveSetups), and follows each formation on the bars
// after it: the trade plays out on what came next.
func liveSignals(cs []market.Candle, h1 []market.Candle, sym, model string) []signal {
	d := 5 * time.Minute
	clock := keylevels.ClockFor("binance:" + sym)
	end := cs[len(cs)-1].Time.Add(d)
	days := Resample(h1, "1d", clock, end)
	crt := FindCRT(Resample(h1, "1h", clock, end), "1h", cs)
	sort.Slice(crt, func(i, j int) bool { return crt[i].End < crt[j].End })
	ctx := LiveContext{Days: days, Trend: TrendAt(days, FindHTF(days, "1d", Defaults)), CRT: crt}
	// A window of bars, and twenty days for the bias to have a trend.
	// Trades open from ICTBLIND_FROM on; the bars before it are only what a
	// trader then had already seen.
	from := LiveWindow + 288*20
	if v := os.Getenv("ICTBLIND_FROM"); v != "" {
		if day, err := time.Parse("2006-01-02", v); err == nil {
			from = max(from, sort.Search(len(cs), func(i int) bool { return !cs[i].Time.Before(day) }))
		}
	}
	ss := LiveSetups(cs, d, from, ctx, model == "kalifiye", model == "eski")
	Follow(ss, cs, d, SetupDefaults)
	b := newTape(cs, d)
	out := make([]signal, len(ss))
	for i, s := range ss {
		out[i] = signal{step: b.at(s.Known) - 1, setup: s}
	}
	return out
}

// blindWalk takes the trades: a random step, then the first formations from it
// on that have not been taken yet, at most three, then another step — until
// n of them filled or none are left. It reports the signals it took and how
// many jumps it made.
func blindWalk(signals []signal, bars, n int, seed int64) (trades []Setup, taken []Setup, jumps int) {
	rng := rand.New(rand.NewSource(seed))
	used := make([]bool, len(signals))
	left := len(signals)
	first := 0
	if len(signals) > 0 {
		first = signals[0].step
	}
	for len(trades) < n && left > 0 && jumps < 1_000_000 {
		jumps++
		at := first + rng.Intn(bars-first)
		i := sort.Search(len(signals), func(i int) bool { return signals[i].step >= at })
		for got := 0; i < len(signals) && got < 3 && len(trades) < n; i++ {
			if used[i] {
				continue
			}
			used[i] = true
			left--
			got++
			s := signals[i].setup
			taken = append(taken, s)
			switch s.State {
			case "won", "lost", "closed":
				trades = append(trades, s)
			}
		}
	}
	return trades, taken, jumps
}

func report(t *testing.T, sym, model string, cs []market.Candle, signals []signal, trades, taken []Setup, jumps int, took time.Duration) {
	tr := time.FixedZone("TR", 3*3600)
	day := func(c market.Candle) string { return c.Time.In(tr).Format("02.01.2006") }
	t.Logf("══ %s 5m · model %s · veri %s → %s (%d bar) · %s", sym, model, day(cs[0]), day(cs[len(cs)-1]), len(cs), took.Round(time.Second))
	byModel := map[string]int{}
	for _, s := range signals {
		byModel[s.setup.Model]++
	}
	t.Logf("   tarihte canlı görünen sinyal: %d %v · atlayış %d · alınan sinyal %d · dolan işlem %d", len(signals), byModel, jumps, len(taken), len(trades))
	sort.Slice(trades, func(i, j int) bool { return trades[i].Known < trades[j].Known })
	line := func(name string, ss []Setup) {
		r := Tally(ss)
		gross, loss := 0.0, 0.0
		streak, worst := 0, 0
		cost := 0.0
		for _, s := range ss {
			if s.Result > 0 {
				gross += s.Result
			} else {
				loss -= s.Result
			}
			if s.Result < 0 {
				streak++
				worst = max(worst, streak)
			} else {
				streak = 0
			}
			// A round trip of 0.07% of the price — a futures maker entry and a
			// taker exit — in units of the trade's risk.
			cost += 0.0007 * s.Entry / math.Abs(s.Entry-s.Stop)
		}
		pf := math.Inf(1)
		if loss > 0 {
			pf = gross / loss
		}
		net := 0.0
		if r.Filled > 0 {
			net = (r.SumR - cost) / float64(r.Filled)
		}
		t.Logf("   %-8s işlem %3d · kazanan %3d kaybeden %3d süre %2d · isabet %4.1f%% · ort %+.2fR (maliyetle %+.2fR) · toplam %+6.1fR · kâr çarpanı %.2f · en derin düşüş %.1fR · en uzun kayıp serisi %d",
			name, r.Filled, r.Won, r.Lost, r.Closed, 100*r.WinRate, r.AvgR, net, r.SumR, pf, r.MaxDD, worst)
	}
	line("hepsi", trades)
	for _, m := range []string{"A", "B"} {
		var ss []Setup
		for _, s := range trades {
			if s.Model == m {
				ss = append(ss, s)
			}
		}
		if len(ss) > 0 {
			line("model "+m, ss)
		}
	}
	years := map[int][]Setup{}
	var ys []int
	for _, s := range trades {
		y := time.Unix(s.Known, 0).Year()
		if _, ok := years[y]; !ok {
			ys = append(ys, y)
		}
		years[y] = append(years[y], s)
	}
	sort.Ints(ys)
	var parts []string
	for _, y := range ys {
		r := Tally(years[y])
		parts = append(parts, fmt.Sprintf("%d: %d işlem %+.1fR", y, r.Filled, r.SumR))
	}
	t.Logf("   yıllara göre: %s", strings.Join(parts, " · "))
	if path := os.Getenv("ICTBLIND_CSV"); path != "" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err == nil {
			for _, s := range trades {
				fmt.Fprintf(f, "%s,%s,%s,%s,%s,%.6g,%.6g,%.6g,%.2f,%s,%.2f\n", sym, model, s.Model, time.Unix(s.Known, 0).In(tr).Format("2006-01-02 15:04"),
					s.Dir, s.Entry, s.Stop, s.Target, s.R, s.State, s.Result)
			}
			f.Close()
		}
	}
}

// loadChunks reads and joins the chunks matching pattern, oldest first, one
// bar a time.
func loadChunks(pattern string) ([]market.Candle, error) {
	paths, err := filepath.Glob(pattern)
	if err != nil || len(paths) == 0 {
		return nil, fmt.Errorf("parça yok: %s", pattern)
	}
	var all []market.Candle
	for _, p := range paths {
		cs, err := loadLab(p)
		if err != nil {
			return nil, err
		}
		all = append(all, cs...)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Time.Before(all[j].Time) })
	out := all[:0]
	for _, c := range all {
		if len(out) > 0 && !c.Time.After(out[len(out)-1].Time) {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}
