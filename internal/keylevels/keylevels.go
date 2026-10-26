// Package keylevels computes what the chart draws over every timeframe: the
// open of the day, week, month, quarter and year, the previous period's high,
// low and midpoint, and for each killzone how wide it ran and how often price
// came back for its high and low.
//
// It is the arithmetic behind two TradingView indicators the trader already
// reads every day — SpacemanBTC's Key Levels and the statistics table of TFO's
// Killzones & Pivots — computed here rather than in the page so that every
// timeframe reads the same numbers, and so that a one-minute chart holding a
// week of bars still knows where the month opened.
//
// Like internal/levels, there is nothing to tune: every figure is an open, a
// high, a low or a count of them over a stated window. Unlike it, the day here
// is the market's own daily candle, not New York midnight — these are the
// levels a trader compares against the platform's daily bar, and ICT's midnight
// open is a different line with a different job.
package keylevels

import (
	"sort"
	"time"
	_ "time/tzdata" // newYork must resolve on a host without zoneinfo

	"trader/internal/instrument"
	"trader/internal/journal"
	"trader/internal/market"
)

// Clock decides where a trading day begins.
type Clock string

const (
	// UTC is crypto's day: midnight UTC, all seven days. It is the candle
	// Binance publishes, and so the one TradingView shows for BTCUSDT.
	UTC Clock = "utc"
	// NY17 is the FX day: it opens at 17:00 New York, the moment the previous
	// one closes, and the weekend belongs to Monday. It is every FX and CFD
	// broker's daily candle — MT5's midnight on a GMT+2/+3 server, OANDA's on
	// TradingView — and CME's day starts inside its 17:00–18:00 halt.
	NY17 Clock = "ny17"
)

// rollHour is the New York hour an NY17 day opens at.
const rollHour = 17

// ClockFor picks the day an instrument is read on. Gold charted through PAXG
// is gold, not a token: it is compared against XAUUSD at the broker, so it
// takes the FX day even though Binance carries it around the clock.
func ClockFor(ref string) Clock {
	if instrument.Infer(ref).Class == instrument.ClassCrypto {
		return UTC
	}
	return NY17
}

var newYork = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}()

// Day returns the trading day t counts towards, as midnight UTC of its date.
func (c Clock) Day(t time.Time) time.Time {
	if c == UTC {
		u := t.UTC()
		return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	}
	ny := t.In(newYork)
	d := time.Date(ny.Year(), ny.Month(), ny.Day(), 0, 0, 0, 0, time.UTC)
	if ny.Hour() >= rollHour {
		d = d.AddDate(0, 0, 1)
	}
	// Friday 17:00 opens Monday: the weekend is Monday's, though only from
	// Sunday's 17:00 reopen does anything trade into it (see Closed).
	switch d.Weekday() {
	case time.Saturday:
		d = d.AddDate(0, 0, 2)
	case time.Sunday:
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// Closed reports whether t falls in the weekend an NY17 market is shut for,
// Friday 17:00 to Sunday 17:00 New York. Bars there are not part of any day.
// Yahoo leaves a stray bar at Friday's close, and Monday's open was read off
// it; gold's token keeps trading all weekend, and the gold market does not —
// at the broker, Monday opens at Sunday's 17:00 price, which is where PAXG is
// then too, not where it stood on Friday.
func (c Clock) Closed(t time.Time) bool {
	if c != NY17 {
		return false
	}
	ny := t.In(newYork)
	switch ny.Weekday() {
	case time.Friday:
		return ny.Hour() >= rollHour
	case time.Saturday:
		return true
	case time.Sunday:
		return ny.Hour() < rollHour
	}
	return false
}

// dayStart is the moment trading day d opens: midnight UTC, or 17:00 New York
// on the weekday before it — Friday for a Monday.
func (c Clock) dayStart(d time.Time) time.Time {
	if c == UTC {
		return d
	}
	back := -1
	if d.Weekday() == time.Monday {
		back = -3
	}
	p := d.AddDate(0, 0, back)
	return time.Date(p.Year(), p.Month(), p.Day(), rollHour, 0, 0, 0, newYork)
}

// periodEnd is the moment the period of frame f keyed k ends: the opening of
// the first trading day that belongs to a later one.
func (c Clock) periodEnd(f Frame, k time.Time) time.Time {
	d := k
	for range 400 {
		d = d.AddDate(0, 0, 1)
		if c == NY17 && (d.Weekday() == time.Saturday || d.Weekday() == time.Sunday) {
			continue
		}
		if !f.key(d).Equal(k) {
			break
		}
	}
	return c.dayStart(d)
}

// Period names the period of frame f that t trades in, keyed as the levels
// key it, and says when that period closes on this clock.
func (c Clock) Period(f Frame, t time.Time) (key, end time.Time) {
	key = f.key(c.Day(t))
	return key, c.periodEnd(f, key)
}

// nextDay is the first moment after t that belongs to a later trading day than
// t does — or, for NY17 across a weekend, the next 17:00, which is harmless:
// asking again then finds the same day.
func (c Clock) nextDay(t time.Time) time.Time {
	if c == UTC {
		return c.Day(t).AddDate(0, 0, 1)
	}
	ny := t.In(newYork)
	next := time.Date(ny.Year(), ny.Month(), ny.Day(), rollHour, 0, 0, 0, newYork)
	if !next.After(t) {
		next = time.Date(ny.Year(), ny.Month(), ny.Day()+1, rollHour, 0, 0, 0, newYork)
	}
	return next
}

/* ── frames ─────────────────────────────────────────────────────────────── */

// Frame names a period length.
type Frame string

const (
	Daily     Frame = "day"
	Weekly    Frame = "week"
	Monthly   Frame = "month"
	Quarterly Frame = "quarter"
	Yearly    Frame = "year"
)

// Frames lists them shortest first.
var Frames = []Frame{Daily, Weekly, Monthly, Quarterly, Yearly}

// key maps a trading day to the period of this frame it belongs to.
func (f Frame) key(day time.Time) time.Time {
	switch f {
	case Weekly:
		// Monday starts the week. NY17 days are never weekend days, and a
		// crypto Sunday ends its week rather than starting one.
		wd := int(day.Weekday())
		if wd == 0 {
			wd = 7
		}
		return day.AddDate(0, 0, 1-wd)
	case Monthly:
		return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	case Quarterly:
		q := (int(day.Month()) - 1) / 3
		return time.Date(day.Year(), time.Month(q*3+1), 1, 0, 0, 0, 0, time.UTC)
	case Yearly:
		return time.Date(day.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return day
}

// Period is one day, week, month… as far as the bars reach. Times are Unix
// seconds, which is what the chart speaks.
type Period struct {
	// Start is the open time of the period's first bar: where its open line
	// begins on the chart. For an FX Monday that is Sunday's 17:00 reopen.
	Start int64   `json:"start"`
	End   int64   `json:"end"` // close of its last bar so far
	Open  float64 `json:"open"`
	High  float64 `json:"high"`
	Low   float64 `json:"low"`
	Close float64 `json:"close"`
	// Partial marks the first period the data reaches: the download began
	// somewhere inside it, so its open is not the period's open and its high
	// and low may not be either. Nothing is drawn from it.
	Partial bool `json:"partial,omitempty"`
	// Until is when the period in progress ends by the calendar. A live price
	// at or after it belongs to the next period, which the page must ask for
	// rather than fold into this one.
	Until int64 `json:"until,omitempty"`
}

// Stats summarises the periods (or sessions) that came before.
type Stats struct {
	// N is how many complete samples the range figures are taken over.
	N           int     `json:"n"`
	AvgRange    float64 `json:"avgRange"`
	MedianRange float64 `json:"medianRange"`
	// HitN is how many samples the hit counts are over. A session's sample is
	// complete only once its window has closed, so this can trail N by one.
	HitN     int `json:"hitN"`
	HighHits int `json:"highHits"`
	LowHits  int `json:"lowHits"`
}

// FrameResult is what one frame contributes: the period in progress, the one
// before it, and how its predecessors behaved.
type FrameResult struct {
	Frame   Frame   `json:"frame"`
	Current *Period `json:"current,omitempty"`
	Prev    *Period `json:"prev,omitempty"`
	// Stats counts, over recent periods, how wide each was and how often it
	// traded through the high or low of the one before it — the question a
	// previous day's high exists to ask.
	Stats Stats `json:"stats"`
}

/* ── sessions ───────────────────────────────────────────────────────────── */

// Run is one occurrence of a killzone.
type Run struct {
	// Start and End are the window on the New York clock, not the bars inside
	// it, so a window the data enters late still ends where the session does.
	Start  int64   `json:"start"`
	End    int64   `json:"end"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Active bool    `json:"active"`
	// HighHit and LowHit say whether price traded through the run's high or
	// low after the window closed, so far. Never set while it is still open:
	// a session making new highs is not taking its own.
	HighHit bool `json:"highHit"`
	LowHit  bool `json:"lowHit"`
}

// SessionResult is one killzone's row of the statistics table.
type SessionResult struct {
	Name string `json:"name"`
	From int    `json:"from"` // minutes after New York midnight
	To   int    `json:"to"`
	// Last is the most recent run, in progress or finished.
	Last *Run `json:"last,omitempty"`
	// Stats counts how wide recent runs were and how often their high and low
	// were traded through before the same killzone came round again.
	Stats Stats `json:"stats"`
}

/* ── the reading ────────────────────────────────────────────────────────── */

// Options controls Compute.
type Options struct {
	// At is the moment being read. Bars after it must already have been
	// removed: the caller knows whether a bar still forming at At is the
	// present (live) or a glimpse of the future (replay).
	At    time.Time
	Clock Clock
	// N is how many past periods and sessions the statistics cover; TFO's
	// table reads 20 by default.
	N int
}

// DefaultN is the statistics' default sample size.
const DefaultN = 20

// Result is everything the chart needs to draw the levels and the table.
type Result struct {
	Clock    Clock           `json:"clock"`
	At       int64           `json:"at"`
	Frames   []FrameResult   `json:"frames"`
	Sessions []SessionResult `json:"sessions"`
	// RefreshAt is the next moment anything here changes shape: a period or a
	// killzone opening or closing. Between those, only live prices move the
	// figures, and the page folds those in itself.
	RefreshAt int64 `json:"refreshAt"`
}

// bar is a candle with the moment it closes.
type bar struct {
	market.Candle
	end time.Time
}

// Compute reads the levels and statistics at opts.At.
//
// hourly is what the periods are measured on: fine enough that a day split at
// 17:00 New York is split exactly, coarse enough that two years of it is a few
// thousand rows. quarter is what the killzones are measured on, since New
// York's morning session opens at 09:30; it also extends the hourly series
// past its last bar, which in replay is the last full hour.
func Compute(hourly, quarter []market.Candle, opts Options) Result {
	if opts.N <= 0 {
		opts.N = DefaultN
	}
	if opts.Clock == "" {
		opts.Clock = UTC
	}
	res := Result{Clock: opts.Clock, At: opts.At.Unix()}

	series := withEnds(hourly, time.Hour, opts.Clock)
	tail := time.Time{}
	if len(series) > 0 {
		tail = series[len(series)-1].end
	}
	q := withEnds(quarter, 15*time.Minute, opts.Clock)
	for _, b := range q {
		if !b.Time.Before(tail) {
			series = append(series, b)
		}
	}
	for _, f := range Frames {
		res.Frames = append(res.Frames, frame(series, f, opts))
	}

	for _, s := range journal.Sessions() {
		res.Sessions = append(res.Sessions, session(q, s, opts))
	}

	res.RefreshAt = refreshAt(opts.At, opts.Clock).Unix()
	return res
}

// withEnds pairs each bar with its close, leaving out the ones the clock says
// the market was shut for.
func withEnds(cs []market.Candle, d time.Duration, clock Clock) []bar {
	out := make([]bar, 0, len(cs))
	for _, c := range cs {
		if !clock.Closed(c.Time) {
			out = append(out, bar{Candle: c, end: c.Time.Add(d)})
		}
	}
	return out
}

// group collects consecutive bars sharing a period key. The bars are in time
// order and the key never goes backwards, so a period is one run of them.
type bucket struct {
	key time.Time
	p   Period
}

func group(series []bar, clock Clock, f Frame) []bucket {
	var out []bucket
	for _, b := range series {
		k := f.key(clock.Day(b.Time))
		if n := len(out); n > 0 && out[n-1].key.Equal(k) {
			p := &out[n-1].p
			p.High = max(p.High, b.High)
			p.Low = min(p.Low, b.Low)
			p.Close = b.Close
			p.End = b.end.Unix()
			continue
		}
		out = append(out, bucket{key: k, p: Period{
			Start: b.Time.Unix(), End: b.end.Unix(),
			Open: b.Open, High: b.High, Low: b.Low, Close: b.Close,
		}})
	}
	return out
}

func frame(series []bar, f Frame, opts Options) FrameResult {
	out := FrameResult{Frame: f}
	buckets := group(series, opts.Clock, f)
	if len(buckets) == 0 {
		return out
	}
	buckets[0].p.Partial = true
	// The period in progress is the newest one anything traded in, as on the
	// platform's own chart: over a weekend, Friday is still the day and its
	// open still the daily open, until Sunday's first bar starts Monday.
	last := buckets[len(buckets)-1]
	cur := last.p
	cur.Until = opts.Clock.periodEnd(f, last.key).Unix()
	out.Current = &cur
	done := buckets[:len(buckets)-1]
	if len(done) > 0 {
		p := done[len(done)-1].p
		out.Prev = &p
	}

	// The partial first period is neither a sample nor anything's
	// predecessor: its range would be short and every period after it would
	// seem to break its high.
	if len(done) > 0 {
		done = done[1:]
	}
	var ranges []float64
	from := max(0, len(done)-opts.N)
	for _, b := range done[from:] {
		ranges = append(ranges, b.p.High-b.p.Low)
	}
	out.Stats = rangeStats(ranges)
	for i := max(1, len(done)-opts.N); i < len(done); i++ {
		out.Stats.HitN++
		if done[i].p.High > done[i-1].p.High {
			out.Stats.HighHits++
		}
		if done[i].p.Low < done[i-1].p.Low {
			out.Stats.LowHits++
		}
	}
	return out
}

func rangeStats(ranges []float64) Stats {
	s := Stats{N: len(ranges)}
	if s.N == 0 {
		return s
	}
	sum := 0.0
	for _, r := range ranges {
		sum += r
	}
	s.AvgRange = sum / float64(s.N)
	sorted := append([]float64(nil), ranges...)
	sort.Float64s(sorted)
	if s.N%2 == 1 {
		s.MedianRange = sorted[s.N/2]
	} else {
		s.MedianRange = (sorted[s.N/2-1] + sorted[s.N/2]) / 2
	}
	return s
}

/* ── killzones ──────────────────────────────────────────────────────────── */

// window returns the run of s that a moment's New York date and minute place
// it in, whether or not the moment is inside it.
func window(s journal.Session, t time.Time) (start, end time.Time) {
	ny := t.In(newYork)
	m := ny.Hour()*60 + ny.Minute()
	day := ny.Day()
	// A window crossing midnight that the moment is past opened the evening
	// before; Asia's ends at midnight, so it never does.
	if s.To <= s.From && m < s.To {
		day--
	}
	start = time.Date(ny.Year(), ny.Month(), day, 0, s.From, 0, 0, newYork)
	length := (s.To - s.From + 1440) % 1440
	end = time.Date(ny.Year(), ny.Month(), day, 0, s.From+length, 0, 0, newYork)
	return start, end
}

func inside(s journal.Session, t time.Time) bool {
	start, end := window(s, t)
	return !t.Before(start) && t.Before(end)
}

type run struct {
	start, end  time.Time
	first, last int // bar indices
	high, low   float64
}

func session(bars []bar, s journal.Session, opts Options) SessionResult {
	out := SessionResult{Name: s.Name, From: s.From, To: s.To}
	var runs []run
	for i, b := range bars {
		if !inside(s, b.Time) {
			continue
		}
		start, end := window(s, b.Time)
		if n := len(runs); n > 0 && runs[n-1].start.Equal(start) {
			r := &runs[n-1]
			r.last = i
			r.high = max(r.high, b.High)
			r.low = min(r.low, b.Low)
			continue
		}
		runs = append(runs, run{start: start, end: end, first: i, last: i, high: b.High, low: b.Low})
	}
	// A run the data enters halfway through has the wrong high and low.
	if len(runs) > 0 && len(bars) > 0 && runs[0].start.Before(bars[0].Time) {
		runs = runs[1:]
	}
	if len(runs) == 0 {
		return out
	}

	// taken reports whether a finished run's high or low was traded through
	// between its close and the next run's open — the window in which TFO's
	// pivot stays live before a fresh one replaces it.
	taken := func(k int) (hi, lo bool) {
		r := runs[k]
		stop := opts.At
		if k+1 < len(runs) {
			stop = runs[k+1].start
		}
		for i := r.last + 1; i < len(bars) && bars[i].Time.Before(stop); i++ {
			if bars[i].Time.Before(r.end) {
				continue
			}
			hi = hi || bars[i].High > r.high
			lo = lo || bars[i].Low < r.low
			if hi && lo {
				break
			}
		}
		return hi, lo
	}

	lastIdx := len(runs) - 1
	l := runs[lastIdx]
	out.Last = &Run{
		Start: l.start.Unix(), End: l.end.Unix(),
		High: l.high, Low: l.low,
		Active: opts.At.Before(l.end),
	}
	if !out.Last.Active {
		out.Last.HighHit, out.Last.LowHit = taken(lastIdx)
	}

	finished := runs
	if out.Last.Active {
		finished = runs[:lastIdx]
	}
	var ranges []float64
	for _, r := range finished[max(0, len(finished)-opts.N):] {
		ranges = append(ranges, r.high-r.low)
	}
	out.Stats = rangeStats(ranges)
	// Only a run whose window has closed has a final answer, which every run
	// but the newest has: the next one opening is what closes it.
	closed := runs[:lastIdx]
	for k := max(0, len(closed)-opts.N); k < len(closed); k++ {
		hi, lo := taken(k)
		out.Stats.HitN++
		if hi {
			out.Stats.HighHits++
		}
		if lo {
			out.Stats.LowHits++
		}
	}
	return out
}

// refreshAt is the next period or killzone boundary after t.
func refreshAt(t time.Time, clock Clock) time.Time {
	next := clock.nextDay(t)
	ny := t.In(newYork)
	for _, s := range journal.Sessions() {
		for d := -1; d <= 1; d++ {
			length := (s.To - s.From + 1440) % 1440
			start := time.Date(ny.Year(), ny.Month(), ny.Day()+d, 0, s.From, 0, 0, newYork)
			end := time.Date(ny.Year(), ny.Month(), ny.Day()+d, 0, s.From+length, 0, 0, newYork)
			for _, b := range []time.Time{start, end} {
				if b.After(t) && b.Before(next) {
					next = b
				}
			}
		}
	}
	return next
}
