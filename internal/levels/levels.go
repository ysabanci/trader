// Package levels finds the reference prices a session-based method reads off a
// chart — the previous day's and week's extremes, and the range the Asian
// session left behind — so they do not have to be drawn by hand every morning.
//
// Only arithmetic lives here. Every level in this package is the highest or
// lowest traded price over a stated window: there is no pattern to recognise,
// no lookback to tune, and two people running it on the same candles get the
// same answer. That is deliberate. The judgement calls of a discretionary
// method belong to the person making them; what a machine can contribute is
// the part that is merely tedious and easy to get slightly wrong by eye.
package levels

import (
	"fmt"
	"sort"
	"time"

	"trader/internal/market"
)

// Kind names what a level is, which is also what decides how it is read: a
// previous-day high is resting liquidity, an Asian range boundary is the edge
// of a session's balance.
type Kind string

const (
	PrevDayHigh   Kind = "pdh"
	PrevDayLow    Kind = "pdl"
	PrevWeekHigh  Kind = "pwh"
	PrevWeekLow   Kind = "pwl"
	AsiaHigh      Kind = "asia_high"
	AsiaLow       Kind = "asia_low"
	PrevDayClose  Kind = "pdc"
	CurrentDayOpn Kind = "dopen"
)

// label is what the chart writes beside the line.
var label = map[Kind]string{
	PrevDayHigh:   "PDH",
	PrevDayLow:    "PDL",
	PrevWeekHigh:  "PWH",
	PrevWeekLow:   "PWL",
	AsiaHigh:      "Asya H",
	AsiaLow:       "Asya L",
	PrevDayClose:  "PDC",
	CurrentDayOpn: "Gün açılışı",
}

// Label returns the short name shown on the chart.
func (k Kind) Label() string {
	if s := label[k]; s != "" {
		return s
	}
	return string(k)
}

// Level is one horizontal reference price.
type Level struct {
	Kind  Kind    `json:"kind"`
	Label string  `json:"label"`
	Price float64 `json:"price"`
	// From is the moment the level became known — the close of the window it
	// was measured over. Nothing may draw or alert on it before this, which is
	// the same rule the backtest and the replay already hold to.
	From time.Time `json:"from"`
	// Window is the span the level was measured over, kept so a chart can show
	// which session produced it rather than only the number.
	WindowStart time.Time `json:"windowStart"`
	WindowEnd   time.Time `json:"windowEnd"`
	// Swept records the first bar that traded through the level and closed back
	// on the original side; nil while the level still stands.
	//
	// A pointer rather than a zero time because omitempty does not drop a zero
	// struct: a plain time.Time here would ship "0001-01-01T00:00:00Z" on every
	// untouched level, and a client asking `if (level.swept)` would read every
	// one of them as taken.
	Swept *time.Time `json:"swept,omitempty"`
}

// Session is the window of a trading session in minutes from midnight UTC.
// Asia is the only one this package needs, but it is expressed generally so the
// boundary is a stated number rather than a constant buried in a calculation.
type Session struct {
	Name      string
	FromHour  int
	UntilHour int
}

// AsiaSession is the Asian range as the rest of this codebase already defines
// it — the same window internal/journal shades on the chart, so a level and the
// band it was measured in cannot disagree.
var AsiaSession = Session{Name: "Asya", FromHour: 0, UntilHour: 6}

// Options controls what Find produces.
type Options struct {
	// Now is the moment the levels are being read at. Anything measured over a
	// window that has not closed yet is left out entirely.
	Now time.Time
	// Session is the intraday range to measure. Zero value means AsiaSession.
	Session Session
	// Location decides where a day starts. A day boundary is a convention, not
	// a fact, and the number a level carries changes with it; nil means UTC,
	// which is what the session bands on the chart already use.
	Location *time.Location
}

// Find computes the levels visible at opts.Now from a series of candles.
//
// The candles must be intraday — a level is measured over a window inside a
// day, so a daily series cannot produce an Asian range. They are expected in
// ascending time order, which is what the feed returns.
func Find(cs []market.Candle, opts Options) ([]Level, error) {
	if len(cs) == 0 {
		return nil, fmt.Errorf("mum yok")
	}
	loc := opts.Location
	if loc == nil {
		loc = time.UTC
	}
	sess := opts.Session
	if sess.UntilHour == 0 && sess.FromHour == 0 {
		sess = AsiaSession
	}
	now := opts.Now
	if now.IsZero() {
		now = cs[len(cs)-1].Time
	}
	// Anything after the moment being read at is dropped before a single level
	// is measured. A caller holding more history than it means to use is the
	// normal case — the feed returns what it has, and replay steps backwards
	// through a series it already downloaded — so the cut belongs here rather
	// than in every caller that must otherwise remember to make it.
	cs = upTo(cs, now)
	if len(cs) == 0 {
		return nil, fmt.Errorf("o ana kadar mum yok")
	}

	days := groupByDay(cs, loc)
	if len(days) == 0 {
		return nil, fmt.Errorf("gün bulunamadı")
	}

	var out []Level
	today := dayKey(now, loc)

	// The previous day is the last one before today that actually traded, which
	// on a Monday is Friday and after a holiday is the day before that. Walking
	// the days that exist rather than subtracting 24 hours is what makes this
	// right on an instrument that does not trade every calendar day.
	if prev, ok := days.before(today); ok {
		bars := days[prev]
		hi, lo := extremes(bars)
		end := barEnd(bars)
		out = append(out,
			Level{Kind: PrevDayHigh, Price: hi, From: end, WindowStart: bars[0].Time, WindowEnd: end},
			Level{Kind: PrevDayLow, Price: lo, From: end, WindowStart: bars[0].Time, WindowEnd: end},
			Level{Kind: PrevDayClose, Price: bars[len(bars)-1].Close, From: end, WindowStart: bars[0].Time, WindowEnd: end},
		)
	}

	// Today's open is known as soon as the day has a bar, so unlike the others
	// it is not held back.
	if bars, ok := days[today]; ok && len(bars) > 0 {
		out = append(out, Level{
			Kind: CurrentDayOpn, Price: bars[0].Open, From: bars[0].Time,
			WindowStart: bars[0].Time, WindowEnd: bars[0].Time,
		})
	}

	// The Asian range is only a level once the session has closed. Reading it
	// while the session is still running would give a number that moves, and a
	// level that moves is not a level.
	if bars, end, ok := sessionBars(days, today, sess, loc); ok && !now.Before(end) {
		hi, lo := extremes(bars)
		out = append(out,
			Level{Kind: AsiaHigh, Price: hi, From: end, WindowStart: bars[0].Time, WindowEnd: end},
			Level{Kind: AsiaLow, Price: lo, From: end, WindowStart: bars[0].Time, WindowEnd: end},
		)
	}

	if bars, end, ok := lastClosedWeek(cs, now, loc); ok {
		hi, lo := extremes(bars)
		out = append(out,
			Level{Kind: PrevWeekHigh, Price: hi, From: end, WindowStart: bars[0].Time, WindowEnd: end},
			Level{Kind: PrevWeekLow, Price: lo, From: end, WindowStart: bars[0].Time, WindowEnd: end},
		)
	}

	for i := range out {
		out[i].Label = out[i].Kind.Label()
		out[i].Swept = sweptAt(cs, out[i])
	}
	return out, nil
}

/* ── sweeps ─────────────────────────────────────────────────────────────── */

// sweptAt finds the first bar after a level was known that traded through it
// and closed back on the side it came from.
//
// Trading through is not the same as taking: on a quiet day price leans on a
// level over and over without anything happening, and an alert on every touch
// is one nobody reads by the second day. The close back inside is what makes it
// a sweep, and it is also why the answer can only be known at a bar's close.
func sweptAt(cs []market.Candle, l Level) *time.Time {
	// Only a pool of resting orders can be taken. A day's open is a reference
	// to measure from; price crossing it is not an event, and reporting one
	// would be inventing meaning the level does not carry.
	if !Sweepable(l.Kind) {
		return nil
	}
	above := isHigh(l.Kind)
	for _, c := range cs {
		if c.Time.Before(l.From) {
			continue
		}
		if above && c.High > l.Price && c.Close <= l.Price {
			t := c.Time
			return &t
		}
		if !above && c.Low < l.Price && c.Close >= l.Price {
			t := c.Time
			return &t
		}
	}
	return nil
}

func isHigh(k Kind) bool {
	switch k {
	case PrevDayHigh, PrevWeekHigh, AsiaHigh:
		return true
	}
	return false
}

// Sweepable reports whether a level is one that can be taken. A day's open and
// a previous close are references to measure from, not pools of resting orders,
// so price crossing them means nothing in particular.
func Sweepable(k Kind) bool {
	switch k {
	case PrevDayHigh, PrevDayLow, PrevWeekHigh, PrevWeekLow, AsiaHigh, AsiaLow:
		return true
	}
	return false
}

/* ── grouping ───────────────────────────────────────────────────────────── */

type dayMap map[string][]market.Candle

func dayKey(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02")
}

func groupByDay(cs []market.Candle, loc *time.Location) dayMap {
	out := dayMap{}
	for _, c := range cs {
		k := dayKey(c.Time, loc)
		out[k] = append(out[k], c)
	}
	return out
}

// before returns the latest day that traded strictly before key.
func (d dayMap) before(key string) (string, bool) {
	keys := make([]string, 0, len(d))
	for k := range d {
		if k < key {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return "", false
	}
	sort.Strings(keys)
	return keys[len(keys)-1], true
}

// sessionBars returns the bars of one day that fall inside a session window,
// along with the moment the window closed.
func sessionBars(days dayMap, key string, s Session, loc *time.Location) ([]market.Candle, time.Time, bool) {
	bars, ok := days[key]
	if !ok || len(bars) == 0 {
		return nil, time.Time{}, false
	}
	var in []market.Candle
	for _, c := range bars {
		h := c.Time.In(loc).Hour()
		if h >= s.FromHour && h < s.UntilHour {
			in = append(in, c)
		}
	}
	if len(in) == 0 {
		return nil, time.Time{}, false
	}
	day := in[0].Time.In(loc)
	end := time.Date(day.Year(), day.Month(), day.Day(), s.UntilHour, 0, 0, 0, loc)
	return in, end, true
}

// lastClosedWeek collects the bars of the most recent week that has finished.
// Weeks start on Monday, which is the convention every FX and crypto desk
// reports on regardless of the day boundary chosen elsewhere.
func lastClosedWeek(cs []market.Candle, now time.Time, loc *time.Location) ([]market.Candle, time.Time, bool) {
	thisWeek := weekStart(now, loc)
	prevStart := thisWeek.AddDate(0, 0, -7)
	var in []market.Candle
	for _, c := range cs {
		t := c.Time.In(loc)
		if !t.Before(prevStart) && t.Before(thisWeek) {
			in = append(in, c)
		}
	}
	if len(in) == 0 {
		return nil, time.Time{}, false
	}
	return in, thisWeek, true
}

func weekStart(t time.Time, loc *time.Location) time.Time {
	d := t.In(loc)
	// Go counts Sunday as 0; a week that starts on Monday needs Sunday to be 7.
	wd := int(d.Weekday())
	if wd == 0 {
		wd = 7
	}
	d = d.AddDate(0, 0, -(wd - 1))
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
}

// upTo returns the bars at or before a moment. The series is ascending, so a
// binary search finds the cut.
func upTo(cs []market.Candle, now time.Time) []market.Candle {
	i := sort.Search(len(cs), func(i int) bool { return cs[i].Time.After(now) })
	return cs[:i]
}

func extremes(cs []market.Candle) (high, low float64) {
	high, low = cs[0].High, cs[0].Low
	for _, c := range cs[1:] {
		if c.High > high {
			high = c.High
		}
		if c.Low < low {
			low = c.Low
		}
	}
	return high, low
}

// barEnd is the moment the last bar of a window closed. The bar's own timestamp
// is its open, so a level measured over it is not known until one bar later.
func barEnd(cs []market.Candle) time.Time {
	last := cs[len(cs)-1]
	if len(cs) < 2 {
		return last.Time
	}
	return last.Time.Add(last.Time.Sub(cs[len(cs)-2].Time))
}
