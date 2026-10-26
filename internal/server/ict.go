package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trader/internal/ict"
	"trader/internal/keylevels"
	"trader/internal/market"
)

// ictBars is how much of a series the ICT reading covers. Enough that the
// gaps and pools still open today are found where they formed; not so much
// that a minute chart drags a year of bars through the detector on every
// close. Older objects are, almost without exception, long filled or taken.
const ictBars = 2000

// setupBars and biasBars are how many candles the two higher rungs are read
// over: the setup frame needs its open gaps and liquidity, the bias frame
// only its swings and its trend.
const (
	setupBars = 400
	biasBars  = 250
)

// routeICT registers ChartGo's ICT reading.
func (s *Server) routeICT(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/ict", s.ictReading)
}

// ictResponse is the reading of one chart: its own objects, the two rungs of
// the ladder above it, and the direction they add up to.
type ictResponse struct {
	Symbol   string      `json:"symbol"`
	Interval string      `json:"interval"`
	At       int64       `json:"at"`
	Replay   bool        `json:"replay"`
	Bars     int         `json:"bars"`
	First    int64       `json:"first"`
	Options  ict.Options `json:"options"`
	Price    float64     `json:"price"` // the last closed bar's close

	CRT        []ict.Range      `json:"crt"`
	CRTFrame   string           `json:"crtFrame"`
	CRTForming *ict.Range       `json:"crtForming,omitempty"`
	CRTError   string           `json:"crtError,omitempty"`
	SMT        []ict.Divergence `json:"smt"`
	SMTWith    string           `json:"smtWith"`
	SMTInverse bool             `json:"smtInverse"`
	SMTError   string           `json:"smtError,omitempty"`
	CISD       []ict.CISD       `json:"cisd"`

	Ladder    ict.Ladder    `json:"ladder"`
	Setup     *frameReading `json:"setup,omitempty"`
	Bias      *frameReading `json:"bias,omitempty"`
	Direction direction     `json:"direction"`
	Midnight  *ict.Open     `json:"midnight,omitempty"`
	IPDA      []ict.IPDA    `json:"ipda"`
	// Draws are the nearest liquidity in the direction's way, nearest first.
	Draws []ict.Draw `json:"draws"`
	// Invalid is the swing on the direction's frame whose close-through turns
	// it: the level that says the read is wrong.
	Invalid *ict.Point `json:"invalid,omitempty"`
	// Killzones says whether entries are placed in killzones at all; a bar of
	// four hours or more spans most of them.
	Killzones bool `json:"killzones"`
	// Setups are the qualified formations in the chart's window, followed to
	// what came of them; Record is the same rules' measured record on this
	// symbol and timeframe, pending while it is first measured. Neither
	// exists above the hour, where a killzone is less than a bar.
	Setups        []ict.Setup      `json:"setups"`
	Record        *formationRecord `json:"record,omitempty"`
	RecordPending bool             `json:"recordPending,omitempty"`
	ict.Result
}

// frameReading is one higher rung, read on its own closed candles.
type frameReading struct {
	Frame   string       `json:"frame"`
	Bars    int          `json:"bars"`
	Forming *ict.Forming `json:"forming,omitempty"`
	Range   *ict.Dealing `json:"range,omitempty"` // the bias rung's dealing range
	Error   string       `json:"error,omitempty"`
	ict.Result
}

// direction is the bias: what the bias frame's structure says, and what the
// reading uses — the trader's own call when one is set.
type direction struct {
	Frame  string  `json:"frame"`
	Auto   ict.Dir `json:"auto,omitempty"`
	Used   ict.Dir `json:"used,omitempty"`
	Manual bool    `json:"manual,omitempty"`
	// Position is where price sits in the bias frame's dealing range, 0 at its
	// low and 1 at its high; Zone names the half.
	Position float64 `json:"position"`
	Zone     string  `json:"zone,omitempty"` // premium | discount
}

// ictReading finds fair value gaps, liquidity, sweeps and breaks of structure
// on a symbol's timeframe and on the two above it — now, or with `at` (Unix
// seconds) at a moment being replayed. Only closed bars are read: an object
// found on a bar still forming is one the next tick can take back.
func (s *Server) ictReading(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	symbol := strings.TrimSpace(q.Get("symbol"))
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}
	iv := market.Interval(q.Get("interval"))
	if !iv.Valid() {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz periyot"))
		return
	}
	canon, err := s.feed.Canonical(symbol)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	now := time.Now().UTC()
	at, replay := now, false
	if v := q.Get("at"); v != "" {
		sec, perr := strconv.ParseInt(v, 10, 64)
		if perr != nil {
			writeErr(w, http.StatusBadRequest, errors.New("geçersiz an"))
			return
		}
		if t := time.Unix(sec, 0).UTC(); t.Before(now) {
			at, replay = t, true
		}
	}
	num := func(k string) float64 {
		v, _ := strconv.ParseFloat(q.Get(k), 64)
		return v
	}
	opts := ict.Options{
		Swing:       int(num("swing")),
		EqualATR:    num("eq"),
		MinGapATR:   num("gap"),
		DisplaceATR: num("disp"),
		HTFSwing:    int(num("htf")),
	}.Clamp()

	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()

	// Markets close at night and at weekends, so the window asked for is wider
	// than the bars wanted; a century of weekly bars is not.
	d := iv.Duration()
	span := min(time.Duration(float64(d)*ictBars*1.6), 15*365*24*time.Hour)
	cs, err := s.feed.Candles(ctx, canon, iv, at.Add(-span), at)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	cs = closedBy(cs, d, at)
	if len(cs) > ictBars {
		cs = cs[len(cs)-ictBars:]
	}

	out := ictResponse{
		Symbol: canon, Interval: string(iv), At: at.Unix(), Replay: replay, Bars: len(cs), Options: opts,
		Result: ict.Find(cs, d, opts), CISD: ict.FindCISD(cs), Ladder: ict.LadderFor(iv),
		CRT: []ict.Range{}, SMT: []ict.Divergence{}, IPDA: []ict.IPDA{}, Draws: []ict.Draw{}, Setups: []ict.Setup{},
		Killzones: d <= time.Hour,
	}
	if len(cs) > 0 {
		out.First = cs[0].Time.Unix()
		out.Price = cs[len(cs)-1].Close
	}

	// Candle ranges are read on the setup rung unless one is named by hand.
	out.CRTFrame = q.Get("crt")
	if out.CRTFrame == "" || out.CRTFrame == "auto" {
		out.CRTFrame = out.Ladder.Setup
	}
	if ict.FrameDuration(out.CRTFrame) <= d {
		out.CRTFrame = "" // off, unknown, or not above the chart's own timeframe
	}
	lr := s.readLadder(ctx, canon, iv, cs, at, opts, out.Ladder, out.CRTFrame)
	out.Setup, out.Bias = lr.setup, lr.bias
	out.CRT, out.CRTForming, out.CRTError = lr.crt, lr.crtForming, lr.crtErr
	out.Midnight, out.IPDA = lr.midnight, lr.ipda

	// SMT against the instrument's natural pair, or one named by hand.
	with, inverse := ict.Pair(canon)
	switch v := strings.TrimSpace(q.Get("smt")); v {
	case "", "auto":
	case "off":
		with = ""
	default:
		if c, cerr := s.feed.Canonical(v); cerr == nil {
			with, inverse = c, q.Get("inv") == "1"
		}
	}
	if with == canon {
		with = ""
	}
	if with != "" && len(cs) > 0 {
		bs, berr := s.feed.Candles(ctx, with, iv, cs[0].Time, at)
		if berr != nil {
			out.SMTError = berr.Error()
		} else {
			out.SMT = ict.FindSMT(cs, closedBy(bs, d, at), d, opts, with, inverse)
		}
	}
	out.SMTWith, out.SMTInverse = with, inverse

	// The direction: the bias rung's structure, or the setup rung's on a chart
	// with nothing above that, or the trader's own call.
	top := out.Bias
	if top == nil {
		top = out.Setup
	}
	if top != nil {
		out.Direction.Frame, out.Direction.Auto = top.Frame, top.Trend
	}
	out.Direction.Used = out.Direction.Auto
	if v := ict.Dir(q.Get("bias")); v == ict.Up || v == ict.Down {
		out.Direction.Used, out.Direction.Manual = v, true
	}
	if top != nil {
		if rg := top.Range; rg != nil {
			out.Direction.Position = rg.Position(out.Price)
			out.Direction.Zone = "discount"
			if out.Direction.Position > 0.5 {
				out.Direction.Zone = "premium"
			}
		}
		switch out.Direction.Used {
		case ict.Up:
			out.Invalid = firstPoint(top.Below, top.Low)
		case ict.Down:
			out.Invalid = firstPoint(top.Above, top.High)
		}
	}

	// Where the direction is drawing price, and where the chart's entries sit.
	unit := out.ATR
	if out.Setup != nil && out.Setup.ATR > 0 {
		unit = out.Setup.ATR
	}
	if out.Direction.Used != "" {
		out.Draws = ict.Nearest(out.Direction.Used, out.Price, lr.draws(out.Direction.Used), 0.1*unit, 3)
	}
	ict.Classify(&out.Result, out.CISD, out.SMT, cs, d, lr.zones, 0.25*unit, out.Direction.Used, out.Killzones)
	if d <= time.Hour {
		out.Setups = formations(cs, d, out.Result, lr.days, opts)
		if !replay {
			out.Record, out.RecordPending = s.formationRecord(canon, iv)
		}
	}
	if out.Setup != nil {
		trimBefore(&out.Setup.Result, out.First)
	}
	if out.Bias != nil {
		trimBefore(&out.Bias.Result, out.First)
	}
	writeJSON(w, http.StatusOK, out)
}

// ladderReading is what the rungs above the chart contribute.
type ladderReading struct {
	setup, bias *frameReading
	crt         []ict.Range
	crtForming  *ict.Range
	crtErr      string
	midnight    *ict.Open
	ipda        []ict.IPDA
	zones       []ict.Zone
	// levels are the liquidity the direction may be drawing to, besides the
	// rungs' own pools; draws picks the side.
	levels []ict.Draw
	// recent are the bars a level is checked against for having been taken
	// since it formed: the finer base series and the chart's own.
	recent [][]market.Candle
	// days are the closed daily candles: the formations' bias and range.
	days []ict.HTF
}

func (l ladderReading) draws(dir ict.Dir) []ict.Draw {
	all := append([]ict.Draw{}, l.levels...)
	for _, fr := range []*frameReading{l.setup, l.bias} {
		if fr != nil {
			all = append(all, ict.PoolDraws(fr.Result, fr.Frame)...)
			if rg := fr.Range; rg != nil {
				all = append(all,
					ict.Draw{Price: rg.High, Label: fr.Frame + " aralık tepesi", Side: "bsl", At: rg.HighAt},
					ict.Draw{Price: rg.Low, Label: fr.Frame + " aralık dibi", Side: "ssl", At: rg.LowAt})
			}
		}
	}
	for _, r := range l.crt {
		if r.State == "open" && r.Dir == dir {
			side := "bsl"
			if dir == ict.Down {
				side = "ssl"
			}
			all = append(all, ict.Draw{Price: r.Target, Label: r.Frame + " CRT hedefi", Side: side, At: r.Start})
		}
	}
	return ict.Untaken(all, l.recent...)
}

// readLadder builds the setup and bias rungs, the candle ranges, and the
// day's references from the finer series each is made of: the quarter hour
// for 15m, the hour for 1h to 1d and an intraday chart's weeks, the
// provider's day for months and a daily chart's weeks.
func (s *Server) readLadder(ctx context.Context, canon string, iv market.Interval, cs []market.Candle, at time.Time, opts ict.Options, ladder ict.Ladder, crtFrame string) ladderReading {
	out := ladderReading{crt: []ict.Range{}, ipda: []ict.IPDA{}}
	if len(cs) == 0 {
		return out
	}
	clock := keylevels.ClockFor(canon)
	intraday := iv.Duration() < 24*time.Hour
	want := map[string]int{}
	for _, f := range []string{ladder.Setup, crtFrame} {
		if f != "" {
			want[f] = setupBars
		}
	}
	if ladder.Bias != "" {
		want[ladder.Bias] = max(want[ladder.Bias], biasBars)
	}
	if iv.Duration() <= 24*time.Hour {
		// The previous day and week, and the IPDA lookbacks.
		want["1d"] = max(want["1d"], 200)
		want["1w"] = max(want["1w"], 2)
	}
	base := func(f string) market.Interval {
		switch {
		case f == "15m":
			return market.Min15
		case f == "1M", !intraday && (f == "1d" || f == "1w"):
			return market.Day1
		}
		return market.Hour1
	}
	reach := map[market.Interval]time.Duration{}
	for f, n := range want {
		b := base(f)
		// Half again for the nights and weekends a market is shut.
		reach[b] = max(reach[b], time.Duration(n)*ict.FrameDuration(f)*3/2)
	}
	limit := map[market.Interval]time.Duration{
		market.Min15: 30 * 24 * time.Hour,
		market.Hour1: klHourlyLookback,
		market.Day1:  15 * 365 * 24 * time.Hour,
	}
	series := map[market.Interval][]market.Candle{}
	failed := map[market.Interval]string{}
	for b, span := range reach {
		got, err := s.feed.Candles(ctx, canon, b, at.Add(-min(span, limit[b])), at)
		if err != nil {
			failed[b] = err.Error()
			continue
		}
		series[b] = closedBy(got, b.Duration(), at)
	}
	type built struct {
		closed  []ict.HTF
		forming *ict.HTF
		err     string
	}
	frames := map[string]built{}
	for f, n := range want {
		b := base(f)
		if e := failed[b]; e != "" {
			frames[f] = built{err: e}
			continue
		}
		closed := ict.Resample(series[b], f, clock, at)
		if len(closed) > n {
			closed = closed[len(closed)-n:]
		}
		// The candle still forming is built from the chart's own bars, finer
		// than any rung above and closed up to the latest one — but a week
		// straddles two months, so a weekly chart's month is built from days.
		src := cs
		if !intraday && iv != market.Day1 {
			src = series[b]
		}
		_, forming := ict.ResampleForming(src, f, clock, at)
		frames[f] = built{closed, forming, ""}
	}
	rung := func(f string) *frameReading {
		if f == "" {
			return nil
		}
		b := frames[f]
		fr := &frameReading{Frame: f, Bars: len(b.closed), Error: b.err}
		fr.Result = ict.FindHTF(b.closed, f, opts)
		fr.Forming = ict.Pending(fr.Result, b.closed, b.forming, f, opts)
		return fr
	}
	out.setup, out.bias = rung(ladder.Setup), rung(ladder.Bias)
	top := out.bias
	if top == nil {
		top = out.setup
	}
	if top != nil {
		b := frames[top.Frame]
		bars := make([]market.Candle, 0, len(b.closed)+1)
		for _, c := range b.closed {
			bars = append(bars, c.Candle)
		}
		if b.forming != nil {
			bars = append(bars, b.forming.Candle)
		}
		top.Range = ict.DealingRange(top.Result, bars)
	}

	if crtFrame != "" {
		b := frames[crtFrame]
		out.crtErr = b.err
		if b.err == "" {
			out.crt = ict.FindCRT(b.closed, crtFrame, cs)
			if p := ict.Pending(ict.Result{}, b.closed, b.forming, crtFrame, opts); p != nil {
				out.crtForming = p.CRT
			}
		}
	}
	if out.setup != nil {
		out.zones = ict.Zones(out.setup.Result, out.setup.Frame, out.crt)
	}

	if iv.Duration() <= time.Hour {
		out.midnight = ict.MidnightOpen(series[market.Hour1], at, clock)
	}
	// The day's references stand from the close of the period that made
	// them; anything traded beyond them since has taken them.
	out.days = frames["1d"].closed
	if days := out.days; len(days) > 0 {
		since := days[len(days)-1].End.Unix()
		out.ipda = ict.Lookbacks(days)
		for _, l := range out.ipda {
			n := strconv.Itoa(l.Days)
			out.levels = append(out.levels,
				ict.Draw{Price: l.High, Label: "IPDA " + n + " tepe", Side: "bsl", At: l.HighAt, From: since},
				ict.Draw{Price: l.Low, Label: "IPDA " + n + " dip", Side: "ssl", At: l.LowAt, From: since})
		}
		pd := days[len(days)-1]
		out.levels = append(out.levels,
			ict.Draw{Price: pd.High, Label: "PDH", Side: "bsl", At: pd.Time.Unix(), From: since},
			ict.Draw{Price: pd.Low, Label: "PDL", Side: "ssl", At: pd.Time.Unix(), From: since})
	}
	if weeks := frames["1w"].closed; len(weeks) > 0 {
		pw := weeks[len(weeks)-1]
		since := pw.End.Unix()
		out.levels = append(out.levels,
			ict.Draw{Price: pw.High, Label: "PWH", Side: "bsl", At: pw.Time.Unix(), From: since},
			ict.Draw{Price: pw.Low, Label: "PWL", Side: "ssl", At: pw.Time.Unix(), From: since})
	}
	for _, b := range []market.Interval{market.Hour1, market.Day1} {
		if s := series[b]; len(s) > 0 {
			out.recent = append(out.recent, s)
		}
	}
	out.recent = append(out.recent, cs)
	if days := frames["1d"].closed; len(days) > 0 {
		since := days[len(days)-1].End.Unix()
		for i := range out.ipda {
			l := &out.ipda[i]
			l.HighTaken = len(ict.Untaken([]ict.Draw{{Price: l.High, Side: "bsl", From: since}}, out.recent...)) == 0
			l.LowTaken = len(ict.Untaken([]ict.Draw{{Price: l.Low, Side: "ssl", From: since}}, out.recent...)) == 0
		}
	}
	return out
}

// trimBefore drops a rung's objects that were over before the chart's first
// bar: nothing on screen can show them. The latest break stays, whenever it
// was — it is the reason the trend is what it is.
func trimBefore(res *ict.Result, first int64) {
	gaps := res.Gaps[:0]
	for _, g := range res.Gaps {
		live := g.State == "open" || g.End >= first
		if inv := g.Inversion; inv != nil && (inv.End == 0 || inv.End >= first) {
			live = true
		}
		if live {
			gaps = append(gaps, g)
		}
	}
	res.Gaps = gaps
	pools := res.Pools[:0]
	for _, p := range res.Pools {
		if p.TakenAt == 0 || p.TakenAt >= first {
			pools = append(pools, p)
		}
	}
	res.Pools = pools
	breaks := res.Breaks[:0]
	for i, b := range res.Breaks {
		if b.At >= first || i == len(res.Breaks)-1 {
			breaks = append(breaks, b)
		}
	}
	res.Breaks = breaks
}

func firstPoint(ps ...*ict.Point) *ict.Point {
	for _, p := range ps {
		if p != nil {
			return p
		}
	}
	return nil
}
