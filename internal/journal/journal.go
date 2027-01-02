// Package journal records the trades a person actually took — on replay or
// live — and scores them in R multiples.
//
// R is the unit that makes discretionary trading measurable. A trade risks the
// distance from entry to stop; what it returns is expressed as a multiple of
// that distance, so a gold trade and a Bitcoin trade become comparable and the
// position size stops distorting the record. Everything here is built on it.
package journal

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // newYork must resolve on a host without zoneinfo
)

// Outcome says how a trade ended.
const (
	OutcomeOpen   = "open"
	OutcomeTarget = "target"
	OutcomeStop   = "stop"
	OutcomeManual = "manual"
)

// The kinds of Trade.Gone.
const (
	GoneDeleted = "deleted" // a demo's trade that was deleted from the Journal
	GonePart    = "part"    // what was taken of one still open
	GonePayout  = "payout"  // a funded account's payout, which no trade made or lost
)

// Trade is one round trip as the trader recorded it.
type Trade struct {
	ID       int64  `json:"id"`
	Symbol   string `json:"symbol"`
	Interval string `json:"interval"`
	Side     string `json:"side"` // "long" or "short"

	EntryTime  time.Time `json:"entryTime"`
	EntryPrice float64   `json:"entryPrice"`
	StopPrice  float64   `json:"stopPrice"`
	// TargetPrice is optional; without it the planned reward is unknown but the
	// realised one is not.
	TargetPrice float64 `json:"targetPrice"`

	ExitTime  time.Time `json:"exitTime"`
	ExitPrice float64   `json:"exitPrice"`
	Outcome   string    `json:"outcome"`

	// MAEPrice is the worst price reached while the trade was open. It is
	// optional and worth recording: without it a journal cannot say how close a
	// day came to a daily loss limit, because the floating loss left no trace.
	MAEPrice float64 `json:"maePrice"`

	// RiskPct is the share of the account put at risk between entry and stop.
	RiskPct float64 `json:"riskPct"`
	// Lots is the position actually taken. It does not enter the R arithmetic —
	// that is the point of R — but it is what was traded, and a journal that
	// cannot say so is missing the one figure the broker statement shows.
	Lots float64 `json:"lots"`

	Setup   string    `json:"setup"`
	Note    string    `json:"note"`
	Created time.Time `json:"created"`
	// Source is empty for a trade recorded by hand and "demo" for one the
	// demo account opened and closed; the store sets it, never the page.
	Source string `json:"source,omitempty"`
	// Gone marks what moved a demo's balance with no trade in the Journal to show for
	// it: only its account, its times and its P&L speak, or for a payout Taken, which
	// left the balance and is no loss. The store makes them up for the sums
	// (store.BookTrades), and none is ever kept.
	Gone  string  `json:"gone,omitempty"`
	Taken float64 `json:"taken,omitempty"`

	// The Journal sheet's columns: what the trader files a trade under and
	// what they make of it afterwards. All optional.
	Account    string `json:"account"`    // a demo's name, or one kept by hand: Challenge Faz 1, Funded…
	SessionTag string `json:"sessionTag"` // the session it was filed under; empty: Session
	Bias       string `json:"bias"`       // the higher timeframe's: Bullish, Bearish, Nötr
	Overnight  string `json:"overnight"`  // Evet / Hayır
	RulesOK    string `json:"rulesOk"`    // Evet / Hayır
	Emotion    string `json:"emotion"`
	Lesson     string `json:"lesson"`
	Shot       string `json:"shot"` // a link to the screenshot
	// MFEPrice is the best price reached while open, MAEPrice's opposite.
	MFEPrice float64 `json:"mfePrice"`
	// PnL is what the trade made in dollars, commission included, and RiskUSD
	// what it risked: the broker's figures, which R is read from when both
	// are known. Nil when not given.
	PnL     *float64 `json:"pnl"`
	RiskUSD *float64 `json:"riskUsd"`

	// The Backtest sheet's columns. Book is "backtest" for a replay trade
	// kept apart from the account's own, empty for the journal. ManualR is
	// a result typed in without prices; MFER the best excursion in R.
	Book        string   `json:"book"`
	RuleVersion string   `json:"ruleVersion"`
	Sample      string   `json:"sample"` // Geliştirme / Kör test
	ManualR     *float64 `json:"manualR"`
	MFER        *float64 `json:"mfeR"`

	// Derived, filled by Enrich and never stored.
	R        float64 `json:"r"`
	PlannedR float64 `json:"plannedR"`
	Session  string  `json:"session"`
	RiskUnit float64 `json:"riskUnit"` // price distance from entry to stop
	// Scored says whether the trade can be measured in R at all. A trade
	// recorded without a stop is a real trade and is kept, but it has no risk
	// unit, so it takes no part in expectancy, profit factor or the account
	// curve. Everything that reads R has to consult this first: counting an
	// unscored trade as 0R would file it as a breakeven and quietly pull the
	// expectancy of the whole journal towards zero.
	Scored bool `json:"scored"`
}

// End is the moment a trade counts at: its exit's, or its entry's while it is open
// and where no exit was written down. What it made moves the balance then.
func (t *Trade) End() time.Time {
	if t.ExitTime.After(t.EntryTime) {
		return t.ExitTime
	}
	return t.EntryTime
}

// Open is a trade that has not ended: filed open, or written down with neither an
// outcome nor a P&L.
func (t *Trade) Open() bool {
	return t.Outcome == OutcomeOpen || t.Outcome == "" && t.PnL == nil
}

// Result is the trade's R as the Journal page has it (web/bookmath.js resultR): what it
// made over what it risked where both are known, commission and swap in, and the price
// move over the stop otherwise. false is a trade with neither.
func (t *Trade) Result() (float64, bool) {
	if t.PnL != nil && t.RiskUSD != nil {
		return *t.PnL / *t.RiskUSD, *t.RiskUSD != 0
	}
	if !(t.EntryPrice > 0) || !(t.StopPrice > 0) || !(t.ExitPrice > 0) || t.EntryPrice == t.StopPrice {
		return 0, false
	}
	return (t.ExitPrice - t.EntryPrice) / (t.EntryPrice - t.StopPrice), true
}

// Validate rejects a trade that cannot be scored.
func (t *Trade) Validate() error {
	if strings.TrimSpace(t.Symbol) == "" {
		return fmt.Errorf("sembol boş olamaz")
	}
	if t.Side != "long" && t.Side != "short" {
		return fmt.Errorf("yön long veya short olmalı")
	}
	// A backtest row with its result typed in as R needs no prices, as in
	// the workbook; everything else is measured from its entry.
	priceless := t.Book == BookBacktest && t.ManualR != nil && t.EntryPrice == 0
	if t.EntryPrice <= 0 && !priceless {
		return fmt.Errorf("giriş fiyatı pozitif olmalı")
	}
	if t.StopPrice < 0 {
		return fmt.Errorf("stop fiyatı negatif olamaz")
	}
	if t.EntryTime.IsZero() {
		return fmt.Errorf("giriş zamanı gerekli")
	}
	// The stop is optional: a trade taken without one is still a trade, it just
	// cannot be scored in R. A stop that is given, though, has to sit on the
	// losing side of the entry. A stop above a long's entry is not a tight
	// trade, it is a typo, and scoring it would produce a negative risk unit and
	// silently invert every R that follows.
	if t.StopPrice > 0 {
		if t.Side == "long" && t.StopPrice >= t.EntryPrice {
			return fmt.Errorf("long işlemde stop girişin altında olmalı")
		}
		if t.Side == "short" && t.StopPrice <= t.EntryPrice {
			return fmt.Errorf("short işlemde stop girişin üstünde olmalı")
		}
	}
	if t.RiskPct < 0 || t.RiskPct > 100 {
		return fmt.Errorf("risk yüzdesi 0 ile 100 arasında olmalı")
	}
	if err := t.validateNotes(); err != nil {
		return err
	}
	switch t.Outcome {
	case OutcomeOpen, "":
	case OutcomeTarget, OutcomeStop, OutcomeManual:
		if t.ExitPrice <= 0 {
			return fmt.Errorf("kapanan işlemde çıkış fiyatı gerekli")
		}
		if t.ExitTime.IsZero() {
			return fmt.Errorf("kapanan işlemde çıkış zamanı gerekli")
		}
		if t.ExitTime.Before(t.EntryTime) {
			return fmt.Errorf("çıkış zamanı girişten önce olamaz")
		}
	default:
		return fmt.Errorf("bilinmeyen sonuç %q", t.Outcome)
	}
	return nil
}

// validateNotes bounds the Journal sheet's free columns. The screenshot is
// shown as a link, so only a web address is taken: anything else in an href
// would be a script waiting for a click.
// BookBacktest marks a trade of the Backtest sheet.
const BookBacktest = "backtest"

func (t *Trade) validateNotes() error {
	if t.Book != "" && t.Book != BookBacktest {
		return fmt.Errorf("bilinmeyen defter %q", t.Book)
	}
	if len([]rune(t.RuleVersion)) > 30 || len([]rune(t.Sample)) > 30 {
		return fmt.Errorf("kural sürümü ve örneklem en fazla 30 karakter")
	}
	if t.ManualR != nil && (*t.ManualR < -20 || *t.ManualR > 100) {
		return fmt.Errorf("manuel R −20 ile 100 arasında olmalı")
	}
	if t.MFER != nil && (*t.MFER < 0 || *t.MFER > 100) {
		return fmt.Errorf("MFE (R) 0 ile 100 arasında olmalı")
	}
	for name, v := range map[string]string{"hesap": t.Account, "seans": t.SessionTag, "bias": t.Bias,
		"gece taşındı": t.Overnight, "kurallara uydum": t.RulesOK, "duygu": t.Emotion, "setup": t.Setup} {
		if len([]rune(v)) > 60 {
			return fmt.Errorf("%s en fazla 60 karakter", name)
		}
	}
	if len([]rune(t.Lesson)) > 2000 || len([]rune(t.Note)) > 2000 {
		return fmt.Errorf("not ve ders en fazla 2000 karakter")
	}
	t.Shot = strings.TrimSpace(t.Shot)
	if t.Shot != "" {
		low := strings.ToLower(t.Shot)
		if len(t.Shot) > 500 || !(strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://")) {
			return fmt.Errorf("ekran görüntüsü http(s) ile başlayan bir bağlantı olmalı")
		}
	}
	if t.MFEPrice < 0 {
		return fmt.Errorf("MFE negatif olamaz")
	}
	if t.RiskUSD != nil && *t.RiskUSD < 0 {
		return fmt.Errorf("risk ($) negatif olamaz")
	}
	return nil
}

// Enrich fills the derived fields. It is called on every read rather than
// stored, so a fix to the arithmetic reaches trades recorded before it.
func (t *Trade) Enrich() {
	if t.Outcome == "" {
		t.Outcome = OutcomeOpen
	}
	t.Session = SessionAt(t.EntryTime)
	if t.StopPrice > 0 {
		t.RiskUnit = math.Abs(t.EntryPrice - t.StopPrice)
	} else {
		t.RiskUnit = 0
	}
	t.Scored = t.RiskUnit > 0
	if !t.Scored {
		t.R, t.PlannedR = 0, 0
		return
	}
	if t.TargetPrice > 0 {
		t.PlannedR = signed(t.Side, t.TargetPrice-t.EntryPrice) / t.RiskUnit
	}
	if t.Outcome == OutcomeOpen || t.ExitPrice <= 0 {
		t.R = 0
		return
	}
	t.R = signed(t.Side, t.ExitPrice-t.EntryPrice) / t.RiskUnit
}

// signed turns a price move into a profit for either direction.
func signed(side string, move float64) float64 {
	if side == "short" {
		return -move
	}
	return move
}

// Closed reports whether the trade has an outcome to score.
func (t *Trade) Closed() bool {
	return t.Outcome != OutcomeOpen && t.Outcome != "" && t.ExitPrice > 0
}

/* ── sessions ───────────────────────────────────────────────────────────── */

// Session is an ICT killzone. The windows are minutes of the day on the New
// York clock, as ICT defines them, and match the boxes the chart draws
// (web/sessions.js), so a trade's tag and the box it was taken in cannot
// disagree. They are the TFO "ICT Killzones" windows the trader reads on
// TradingView; minutes, because New York's morning killzone opens at 09:30.
//
// They used to be fixed UTC hours, which is right only while New York is on
// standard time: from March to November every band sat an hour late, and so
// did every trade's session tag.
//
// To <= From means the window crosses New York midnight.
type Session struct {
	Name string `json:"name"`
	From int    `json:"from"` // minutes after New York midnight
	To   int    `json:"to"`
}

// contains reports whether minute m of the New York day falls in the window.
func (s Session) contains(m int) bool {
	if s.From < s.To {
		return m >= s.From && m < s.To
	}
	return m >= s.From || m < s.To
}

// newYork anchors the killzones. The zone database is embedded (time/tzdata)
// so this does not depend on the host shipping zoneinfo.
var newYork = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}()

// Sessions lists the killzones in the order the trading day meets them.
func Sessions() []Session {
	return []Session{
		{"Asya", 20 * 60, 0},
		{"Londra", 2 * 60, 5 * 60},
		{"NY AM", 9*60 + 30, 11 * 60},
		{"NY öğle", 12 * 60, 13 * 60},
		{"NY PM", 13*60 + 30, 16 * 60},
	}
}

// SessionAt names the killzone a moment falls in, or "seans dışı".
func SessionAt(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	ny := t.In(newYork)
	m := ny.Hour()*60 + ny.Minute()
	for _, s := range Sessions() {
		if s.contains(m) {
			return s.Name
		}
	}
	return "seans dışı"
}

/* ── statistics ─────────────────────────────────────────────────────────── */

// Stats summarises a set of trades in R.
type Stats struct {
	Trades int `json:"trades"`
	// Unscored counts the trades recorded without a stop. They are part of the
	// record but not of the arithmetic, and saying how many there are is the
	// difference between a figure that is narrow and one that is misleading.
	Unscored  int `json:"unscored"`
	Closed    int `json:"closed"`
	Wins      int `json:"wins"`
	Losses    int `json:"losses"`
	Breakeven int `json:"breakeven"`

	WinRatePct float64 `json:"winRatePct"`
	TotalR     float64 `json:"totalR"`
	// Expectancy is the average R per closed trade: what one unit of risk
	// returns on average, which is the number that decides whether a method is
	// worth trading at all.
	Expectancy float64 `json:"expectancy"`
	AvgWinR    float64 `json:"avgWinR"`
	AvgLossR   float64 `json:"avgLossR"`
	BestR      float64 `json:"bestR"`
	WorstR     float64 `json:"worstR"`
	// ProfitFactorR is gross win over gross loss, both in R. It is null-worthy:
	// with no losing trade there is no ratio, only an absence of one.
	ProfitFactorR   float64 `json:"profitFactorR"`
	HasProfitFactor bool    `json:"hasProfitFactor"`
	// MaxLossStreak is the run of consecutive losses, which is what a risk
	// percentage has to survive.
	MaxLossStreak int `json:"maxLossStreak"`
}

// Bucket is one slice of the journal — a setup, a session, a symbol.
type Bucket struct {
	Key   string `json:"key"`
	Stats Stats  `json:"stats"`
}

// Summary is the whole journal scored, plus the cuts worth looking at.
type Summary struct {
	Overall   Stats    `json:"overall"`
	BySetup   []Bucket `json:"bySetup"`
	BySession []Bucket `json:"bySession"`
	BySymbol  []Bucket `json:"bySymbol"`
}

// Summarise scores trades overall and by each cut. Trades are enriched first,
// so callers may pass raw records.
func Summarise(trades []Trade) Summary {
	for i := range trades {
		trades[i].Enrich()
	}
	return Summary{
		Overall:   Compute(trades),
		BySetup:   bucket(trades, func(t Trade) string { return orDash(t.Setup) }),
		BySession: bucket(trades, func(t Trade) string { return orDash(t.Session) }),
		BySymbol:  bucket(trades, func(t Trade) string { return orDash(t.Symbol) }),
	}
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func bucket(trades []Trade, key func(Trade) string) []Bucket {
	groups := map[string][]Trade{}
	for _, t := range trades {
		k := key(t)
		groups[k] = append(groups[k], t)
	}
	out := make([]Bucket, 0, len(groups))
	for k, ts := range groups {
		out = append(out, Bucket{Key: k, Stats: Compute(ts)})
	}
	// Ranked by expectancy, because the question a journal answers is which
	// setup or session is actually worth taking.
	sort.Slice(out, func(i, j int) bool {
		if out[i].Stats.Closed != out[j].Stats.Closed && (out[i].Stats.Closed == 0 || out[j].Stats.Closed == 0) {
			return out[i].Stats.Closed > out[j].Stats.Closed
		}
		if out[i].Stats.TotalR != out[j].Stats.TotalR {
			return out[i].Stats.TotalR > out[j].Stats.TotalR
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// Compute scores one set of trades. Open trades count towards Trades but not
// towards anything that needs an outcome.
func Compute(trades []Trade) Stats {
	st := Stats{Trades: len(trades)}
	var grossWin, grossLoss float64
	var streak int
	st.BestR, st.WorstR = math.Inf(-1), math.Inf(1)

	for i := range trades {
		t := trades[i]
		t.Enrich()
		// Without a risk unit there is no R to add, and adding zero would file
		// the trade as a breakeven rather than as absent.
		if !t.Scored {
			st.Unscored++
			continue
		}
		if !t.Closed() {
			continue
		}
		st.Closed++
		st.TotalR += t.R
		st.BestR = math.Max(st.BestR, t.R)
		st.WorstR = math.Min(st.WorstR, t.R)

		switch {
		case t.R > 0:
			st.Wins++
			grossWin += t.R
			streak = 0
		case t.R < 0:
			st.Losses++
			grossLoss += -t.R
			streak++
			st.MaxLossStreak = max(st.MaxLossStreak, streak)
		default:
			st.Breakeven++
			streak = 0
		}
	}

	if st.Closed == 0 {
		st.BestR, st.WorstR = 0, 0
		return st
	}
	st.WinRatePct = float64(st.Wins) / float64(st.Closed) * 100
	st.Expectancy = st.TotalR / float64(st.Closed)
	if st.Wins > 0 {
		st.AvgWinR = grossWin / float64(st.Wins)
	}
	if st.Losses > 0 {
		st.AvgLossR = -grossLoss / float64(st.Losses)
		st.ProfitFactorR = grossWin / grossLoss
		st.HasProfitFactor = true
	}
	return st
}

/* ── account curve ──────────────────────────────────────────────────────── */

// Curve turns the journal into the account history a prop rule engine reads.
//
// Sizing is by risk: each trade stakes RiskPct of the balance it opened with,
// so the result compounds the way a real account does and an R multiple becomes
// money. Trades are walked in exit order because that is when the balance moved.
//
// The curve is honest about what a journal knows. Balance steps at the exit; the
// floating value in between is invisible unless the trade recorded its worst
// price, and where it did, that low is emitted as its own observation so a daily
// loss limit is measured against the loss the account actually carried.
func Curve(trades []Trade, initialBalance, defaultRiskPct float64) ([]Point, []time.Time) {
	closed := make([]Trade, 0, len(trades))
	for i := range trades {
		t := trades[i]
		t.Enrich()
		// A trade with no stop cannot be sized by risk, so there is no honest
		// way to say what it did to the balance. It stays out of the curve
		// rather than being sized by a guess.
		if t.Closed() && t.Scored {
			closed = append(closed, t)
		}
	}
	sort.Slice(closed, func(i, j int) bool { return closed[i].ExitTime.Before(closed[j].ExitTime) })

	balance := initialBalance
	points := []Point{}
	entries := make([]time.Time, 0, len(closed))

	for _, t := range closed {
		risk := t.RiskPct
		if risk <= 0 {
			risk = defaultRiskPct
		}
		amount := balance * risk / 100
		entries = append(entries, t.EntryTime)

		// Opening the trade moves nothing yet.
		points = append(points, Point{Time: t.EntryTime, Equity: balance, Balance: balance})

		if t.MAEPrice > 0 && t.RiskUnit > 0 {
			adverse := signed(t.Side, t.MAEPrice-t.EntryPrice) / t.RiskUnit
			if adverse < 0 {
				points = append(points, Point{
					Time:    midpoint(t.EntryTime, t.ExitTime),
					Equity:  balance + adverse*amount,
					Balance: balance,
				})
			}
		}

		balance += t.R * amount
		points = append(points, Point{Time: t.ExitTime, Equity: balance, Balance: balance})
	}
	return points, entries
}

// Point mirrors the observation shape the prop package evaluates. It is
// redeclared rather than imported so the journal does not depend on the rule
// engine; the server joins the two.
type Point struct {
	Time    time.Time
	Equity  float64
	Balance float64
}

func midpoint(a, b time.Time) time.Time {
	if !b.After(a) {
		return a
	}
	return a.Add(b.Sub(a) / 2)
}
