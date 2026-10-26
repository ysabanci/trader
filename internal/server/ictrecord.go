package server

import (
	"context"
	"log"
	"sync"
	"time"

	"trader/internal/ict"
	"trader/internal/keylevels"
	"trader/internal/market"
)

// A formation is only worth drawing next to its record: how the same rules
// did on the same symbol and timeframe over the last months. The record is
// measured with exactly the code that finds the formations on the chart,
// over recordDays of bars — tens of thousands on a five-minute chart, too
// many to read on every bar close — so it is measured in the background and
// kept for recordTTL.
const (
	recordDays = 200
	recordTTL  = 6 * time.Hour
)

// formationRecord is the record the chart shows: the stretch it covers and
// the tally over it.
type formationRecord struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
	Days int   `json:"days"`
	ict.Record
}

type recordEntry struct {
	rec  *formationRecord
	at   time.Time
	busy bool
}

type recordCache struct {
	mu sync.Mutex
	m  map[string]*recordEntry
}

// formationRecord returns the fresh record for a symbol's timeframe, or nil
// and true while it is being measured. A stale one is still returned while
// its successor is measured.
func (s *Server) formationRecord(canon string, iv market.Interval) (*formationRecord, bool) {
	key := canon + "|" + string(iv)
	c := &s.records
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]*recordEntry{}
	}
	e := c.m[key]
	if e == nil {
		e = &recordEntry{}
		c.m[key] = e
	}
	if e.rec != nil && time.Since(e.at) < recordTTL {
		return e.rec, false
	}
	if !e.busy {
		e.busy = true
		go s.measureRecord(key, canon, iv)
	}
	return e.rec, e.rec == nil
}

func (s *Server) measureRecord(key, canon string, iv market.Interval) {
	rec, err := s.measure(canon, iv)
	c := &s.records
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.m[key]
	e.busy = false
	if err != nil {
		log.Printf("ict: %s %s sicili ölçülemedi: %v", canon, iv, err)
		return
	}
	e.rec, e.at = rec, time.Now()
}

// measure runs the qualified model over recordDays of closed bars.
func (s *Server) measure(canon string, iv market.Interval) (*formationRecord, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	now := time.Now().UTC()
	from := now.Add(-recordDays * 24 * time.Hour)
	d := iv.Duration()
	cs, err := s.feed.Candles(ctx, canon, iv, from, now)
	if err != nil {
		return nil, err
	}
	cs = closedBy(cs, d, now)
	h1, err := s.feed.Candles(ctx, canon, market.Hour1, from.Add(-30*24*time.Hour), now)
	if err != nil {
		return nil, err
	}
	days := ict.Resample(closedBy(h1, time.Hour, now), "1d", keylevels.ClockFor(canon), now)
	ss := formations(cs, d, ict.Find(cs, d, ict.Defaults), days, ict.Defaults)
	rec := &formationRecord{Days: recordDays, Record: ict.Tally(ss)}
	if len(cs) > 0 {
		rec.From, rec.To = cs[0].Time.Unix(), cs[len(cs)-1].Time.Unix()
	}
	return rec, nil
}

// formations finds, follows and qualifies the model's formations on a
// chart's bars, the bias read off the daily candles as it stood at each.
func formations(cs []market.Candle, d time.Duration, res ict.Result, days []ict.HTF, opts ict.Options) []ict.Setup {
	if len(cs) == 0 || len(days) == 0 {
		return []ict.Setup{}
	}
	trend := ict.TrendAt(days, ict.FindHTF(days, "1d", opts))
	ss := ict.FindSetupsA(cs, d, res, ict.SetupDefaults)
	ict.Follow(ss, cs, d, ict.SetupDefaults)
	return ict.Qualify(ss, days, trend)
}
