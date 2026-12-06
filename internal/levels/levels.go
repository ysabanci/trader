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
	_ "time/tzdata" // newYork must resolve on a host without zoneinfo

	"trader/internal/journal"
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
	// The London killzone's range, read like the Asian one; only when asked
	// (Options.London).
	LondonHigh Kind = "london_high"
	LondonLow  Kind = "london_low"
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
	LondonHigh:    "Londra H",
	LondonLow:     "Londra L",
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

// Session is the window of a trading session in minutes after midnight on the
// clock of Options.Location. UntilMin at or before FromMin means the window
// crosses midnight: it opens on the evening before the day it belongs to.
type Session struct {
	Name     string
	FromMin  int
	UntilMin int
}

// crossesMidnight reports whether the window opens on the previous evening.
func (s Session) crossesMidnight() bool { return s.UntilMin <= s.FromMin }

// AsiaSession is the Asian range as internal/journal defines it: 20:00 to
// midnight New York, the evening before the day it belongs to — the box the
// chart draws. It is read from there rather than
// restated, so a level and the band it was measured in cannot disagree. They
// once did: the band moved to the New York clock and this stayed at 00–06
// UTC, an hour off all summer.
var AsiaSession = sessionNamed("Asya")

// LondonSession is the London killzone as internal/journal defines it.
var LondonSession = sessionNamed("Londra")

func sessionNamed(name string) Session {
	for _, s := range journal.Sessions() {
		if s.Name == name {
			return Session{Name: s.Name, FromMin: s.From, UntilMin: s.To}
		}
	}
	panic("levels: journal.Sessions() " + name + " seansını içermiyor")
}

// newYork is the default clock: the killzones, and so the Asian range, are
// defined on it, and a day that starts at New York midnight is the one those
// windows are laid out in.
var newYork = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}()

// Options controls what Find produces.
type Options struct {
	// Now is the moment the levels are being read at. Anything measured over a
	// window that has not closed yet is left out entirely.
	Now time.Time
	// Session is the intraday range to measure. Zero value means AsiaSession.
	Session Session
	// Location decides where a day starts and which clock Session's hours are
	// on. A day boundary is a convention, not a fact, and the number a level
	// carries changes with it; nil means New York, the clock the session bands
	// on the chart use.
	Location *time.Location
	// London also measures today's London killzone range, once it has closed.
	London bool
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
		loc = newYork
	}
	sess := opts.Session
	if sess.UntilMin == 0 && sess.FromMin == 0 {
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

	cal := newCalendar(cs, loc)
	days := cal.group(cs)
	if len(days) == 0 {
		return nil, fmt.Errorf("gün bulunamadı")
	}

	var out []Level
	today := cal.day(now)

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

	// Today's open is the first price at or after midnight. A Sunday evening
	// that joined Monday trades before it, but it is not where Monday opened.
	// It is known as soon as that bar exists, so unlike the others it is not
	// held back.
	midnight := cal.start(today)
	for _, c := range days[today] {
		if !c.Time.Before(midnight) {
			out = append(out, Level{
				Kind: CurrentDayOpn, Price: c.Open, From: c.Time,
				WindowStart: c.Time, WindowEnd: c.Time,
			})
			break
		}
	}

	// The Asian range is only a level once the session has closed. Reading it
	// while the session is still running would give a number that moves, and a
	// level that moves is not a level.
	if bars, end, ok := sessionBars(cs, midnight, sess, loc); ok && !now.Before(end) {
		hi, lo := extremes(bars)
		out = append(out,
			Level{Kind: AsiaHigh, Price: hi, From: end, WindowStart: bars[0].Time, WindowEnd: end},
			Level{Kind: AsiaLow, Price: lo, From: end, WindowStart: bars[0].Time, WindowEnd: end},
		)
	}

	if opts.London {
		if bars, end, ok := sessionBars(cs, midnight, LondonSession, loc); ok && !now.Before(end) {
			hi, lo := extremes(bars)
			out = append(out,
				Level{Kind: LondonHigh, Price: hi, From: end, WindowStart: bars[0].Time, WindowEnd: end},
				Level{Kind: LondonLow, Price: lo, From: end, WindowStart: bars[0].Time, WindowEnd: end},
			)
		}
	}

	if bars, end, ok := lastClosedWeek(cs, cal, today); ok {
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
	case PrevDayHigh, PrevWeekHigh, AsiaHigh, LondonHigh:
		return true
	}
	return false
}

// Sweepable reports whether a level is one that can be taken. A day's open and
// a previous close are references to measure from, not pools of resting orders,
// so price crossing them means nothing in particular.
func Sweepable(k Kind) bool {
	switch k {
	case PrevDayHigh, PrevDayLow, PrevWeekHigh, PrevWeekLow, AsiaHigh, AsiaLow, LondonHigh, LondonLow:
		return true
	}
	return false
}

/* ── grouping ───────────────────────────────────────────────────────────── */

type dayMap map[string][]market.Candle

func dayKey(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02")
}

// lateStartHour is the hour from which a calendar day whose first bar comes
// that late counts as the start of the next one.
//
// Forex and metals reopen on Sunday evening: EURUSD's first bar of the week is
// 19:00 New York. Counted as a day of its own, that stub became Monday's
// "previous day", and Monday's PDH, PDL and PDC were read off a few thin hours
// instead of Friday. A day that only begins in the afternoon or evening is the
// next day's session opening early, and it is folded into that day — and so
// into that day's week. Crypto, trading from Sunday midnight, is untouched.
const lateStartHour = 12

// calendar maps moments to the trading day they count towards.
type calendar struct {
	loc  *time.Location
	roll map[string]string // calendar day -> the day it was folded into
}

func newCalendar(cs []market.Candle, loc *time.Location) calendar {
	first := map[string]time.Time{}
	var keys []string
	for _, c := range cs {
		k := dayKey(c.Time, loc)
		if _, ok := first[k]; !ok {
			first[k] = c.Time
			keys = append(keys, k)
		}
	}
	cal := calendar{loc: loc, roll: map[string]string{}}
	// Latest first, so a late day folding into another late day lands where
	// that one did.
	for i := len(keys) - 1; i >= 0; i-- {
		k := keys[i]
		if first[k].In(loc).Hour() < lateStartHour {
			continue
		}
		next := cal.start(k).AddDate(0, 0, 1).Format("2006-01-02")
		if to, ok := cal.roll[next]; ok {
			next = to
		}
		cal.roll[k] = next
	}
	return cal
}

// day returns the trading day t counts towards.
func (c calendar) day(t time.Time) string {
	k := dayKey(t, c.loc)
	if to, ok := c.roll[k]; ok {
		return to
	}
	return k
}

// start returns local midnight of a day key.
func (c calendar) start(key string) time.Time {
	d, err := time.ParseInLocation("2006-01-02", key, c.loc)
	if err != nil {
		return time.Time{}
	}
	return d
}

func (c calendar) group(cs []market.Candle) dayMap {
	out := dayMap{}
	for _, b := range cs {
		k := c.day(b.Time)
		out[k] = append(out[k], b)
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

// sessionBars returns the bars inside the day's session window, along with the
// moment the window closed. midnight is the start of the day; a window that
// crosses midnight opens on the evening before it, so the Asian range of a
// Monday includes the Sunday evening open.
func sessionBars(cs []market.Candle, midnight time.Time, s Session, loc *time.Location) ([]market.Candle, time.Time, bool) {
	y, m, d := midnight.Date()
	fromDay := d
	if s.crossesMidnight() {
		fromDay--
	}
	start := time.Date(y, m, fromDay, 0, s.FromMin, 0, 0, loc)
	end := time.Date(y, m, d, 0, s.UntilMin, 0, 0, loc)
	var in []market.Candle
	for _, c := range cs {
		if !c.Time.Before(start) && c.Time.Before(end) {
			in = append(in, c)
		}
	}
	if len(in) == 0 {
		return nil, time.Time{}, false
	}
	return in, end, true
}

// lastClosedWeek collects the bars of the most recent week that has finished.
// Weeks start on Monday at midnight, which is the convention every FX and
// crypto desk reports on; a Sunday evening folded into Monday belongs to the
// week it opens. The level is known once the week's last bar has closed,
// which for a market shut over the weekend is Friday evening, not Monday.
func lastClosedWeek(cs []market.Candle, cal calendar, today string) ([]market.Candle, time.Time, bool) {
	thisWeek := weekStart(cal.start(today))
	prevStart := thisWeek.AddDate(0, 0, -7)
	var in []market.Candle
	for _, c := range cs {
		d := cal.start(cal.day(c.Time))
		if !d.Before(prevStart) && d.Before(thisWeek) {
			in = append(in, c)
		}
	}
	if len(in) == 0 {
		return nil, time.Time{}, false
	}
	end := barEnd(in)
	if end.After(thisWeek) {
		end = thisWeek
	}
	return in, end, true
}

func weekStart(t time.Time) time.Time {
	// Go counts Sunday as 0; a week that starts on Monday needs Sunday to be 7.
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	return time.Date(t.Year(), t.Month(), t.Day()-(wd-1), 0, 0, 0, 0, t.Location())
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
