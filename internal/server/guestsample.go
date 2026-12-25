package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	"trader/internal/health"
	"trader/internal/lang"
	"trader/internal/market"
	"trader/internal/prop"
	"trader/internal/store"
)

// The sample account a guest sees (guest.go). Its trades are worked out on
// real candles by two plain rules, so every entry, stop and exit stands on
// the chart where the price really was, and the result is whatever it is:
// some weeks the sample loses. It is built again every day, so it never shows
// a month-old journal.

const (
	guestRefresh = 24 * time.Hour
	guestRetry   = 10 * time.Minute
	// guestBuiltKey holds when the sample was built. It is written last, so
	// a sample without it is one that stopped halfway.
	guestBuiltKey = "guest.built"
	guestDays     = 42
	guestRisk     = 0.005 // of the balance, per trade
)

// guestTrades are the symbols the sample trades, in turn.
var guestTrades = []string{"binancef:XAUUSDT", "binance:BTCUSDT", "hl:XYZ100", "yahoo:EURUSD=X", "binance:ETHUSDT"}

type guestBuilt struct {
	At time.Time `json:"at"`
}

// RunGuest lets visitors in without an account until ctx ends: it keeps the
// sample account built and fresh, and clears up after the others.
func (s *Server) RunGuest(ctx context.Context) {
	s.guestsOn.Store(true)
	go s.guestHousekeeping(ctx)
	for {
		wait, now := guestRefresh, time.Now()
		var b guestBuilt
		err := s.store.Pref(guestOwner, guestBuiltKey, &b)
		switch age := now.Sub(b.At); {
		case err == nil && age < guestRefresh:
			wait = guestRefresh - age
			s.guestReady.Store(true)
		default:
			if err := s.buildGuest(ctx, now); err != nil {
				if ctx.Err() != nil {
					return
				}
				// Yesterday's sample stays up when only the candles failed.
				log.Printf("örnek hesap kurulamadı, %s sonra tekrar: %v", guestRetry, err)
				wait = guestRetry
			} else {
				s.guestReady.Store(true)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// guestTrade is one trade of the sample: where a rule entered and what the
// candles after it did.
type guestTrade struct {
	pos     store.DemoPosition
	setup   string
	exit    float64
	exitAt  time.Time
	outcome string // store.DemoOpen while neither end was reached
	mae     float64
	mfe     float64
}

const (
	setupTrend = "Trend takibi"
	setupFade  = "Geri dönüş"
)

// buildGuest writes the sample account anew. The candles are read first: what
// can fail or take seconds is over before the old sample goes.
func (s *Server) buildGuest(ctx context.Context, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	from := now.Add(-(guestDays + 5) * 24 * time.Hour)
	bars := map[string][]market.Candle{}
	for _, sym := range guestTrades {
		cs, err := s.feed.Candles(ctx, sym, "1h", from, now)
		if err != nil || len(cs) < 100 {
			log.Printf("örnek hesap: %s mumları okunamadı (%d mum): %v", sym, len(cs), err)
			continue
		}
		bars[sym] = cs
	}
	if len(bars) == 0 {
		return errors.New("hiçbir sembolün mumu okunamadı")
	}
	var done []guestTrade
	for n, day := 0, guestDays; day >= 1; day-- {
		at := now.UTC().AddDate(0, 0, -day).Truncate(24 * time.Hour)
		if wd := at.Weekday(); wd == time.Saturday || wd == time.Sunday || day%4 == 0 {
			continue
		}
		sym := guestTrades[n%len(guestTrades)]
		setup := setupTrend
		if n%3 == 2 {
			setup = setupFade
		}
		hour := []int{7, 13, 14, 9}[n%4]
		n++
		i := barAt(bars[sym], at.Add(time.Duration(hour)*time.Hour))
		if i < 0 {
			continue
		}
		if t, ok := s.guestTrade(ctx, sym, bars[sym], i, setup, false); ok && t.outcome != store.DemoOpen {
			done = append(done, t)
		}
	}
	// One position open now: the latest entry its stop and target still hold.
	var open *guestTrade
	for back := 3; back <= 12 && open == nil; back++ {
		for _, sym := range []string{"binance:BTCUSDT", "binance:ETHUSDT", "binancef:XAUUSDT"} {
			cs := bars[sym]
			if len(cs) < 100 {
				continue
			}
			if t, ok := s.guestTrade(ctx, sym, cs, len(cs)-1-back, setupTrend, true); ok && t.outcome == store.DemoOpen {
				open = &t
				break
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.writeGuest(bars, done, open, now)
}

// barAt is the index of the bar that opened at t, -1 without one.
func barAt(cs []market.Candle, t time.Time) int {
	for i, c := range cs {
		if c.Time.Equal(t) {
			return i
		}
	}
	return -1
}

// guestTrade enters at the close of bar i — with the last day's drift
// (setupTrend) or against the last six hours' move (setupFade) — and walks
// the bars after it to the stop, the target or two days. A bar that reaches
// both counts as the stop, and one that opened past either fills at its
// open. running leaves a trade past the last bar open.
func (s *Server) guestTrade(ctx context.Context, sym string, cs []market.Candle, i int, setup string, running bool) (guestTrade, bool) {
	if i < 24 || i >= len(cs)-1 {
		return guestTrade{}, false
	}
	entry := cs[i].Close
	var mean, atr float64
	for _, c := range cs[i-23 : i+1] {
		mean += c.Close / 24
		atr += (c.High - c.Low) / 24
	}
	if !(atr > 0) {
		return guestTrade{}, false
	}
	long := entry >= mean
	if setup == setupFade {
		long = entry < cs[i-6].Close
	}
	stopDist, reward := 1.5*atr, 2.0
	if running {
		stopDist = 3 * atr
	}
	p := store.DemoPosition{Owner: guestOwner, Symbol: sym, Side: "long", Entry: tidy(entry, entry/10), EntryTime: barEnd(cs[i])}
	p.Stop, p.Target = entry-stopDist, entry+reward*stopDist
	if !long {
		p.Side, p.Stop, p.Target = "short", entry+stopDist, entry-reward*stopDist
	}
	p.Stop, p.Target = tidy(p.Stop, entry), tidy(p.Target, entry)
	var err error
	if p.Contract, p.Rate, err = s.DemoValue(ctx, sym); err != nil || !(p.Contract*p.Rate > 0) {
		return guestTrade{}, false
	}
	lots := demoStart * guestRisk / (stopDist * p.Contract * p.Rate)
	p.Lots = math.Max(0.01, math.Round(lots*100)/100)

	t := guestTrade{pos: p, setup: setup, outcome: store.DemoOpen, mae: entry, mfe: entry}
	for j := i + 1; j < len(cs); j++ {
		c := cs[j]
		worst, best := c.Low, c.High
		if !long {
			worst, best = c.High, c.Low
		}
		sign := 1.0
		if !long {
			sign = -1
		}
		stopped := sign*(worst-p.Stop) <= 0
		reached := sign*(best-p.Target) >= 0
		if sign*(worst-t.mae) < 0 {
			t.mae = worst
		}
		if !stopped && sign*(best-t.mfe) > 0 {
			t.mfe = best
		}
		t.exitAt = barEnd(c)
		switch {
		case stopped:
			t.exit, t.outcome = p.Stop, store.DemoHitSL
			if sign*(c.Open-p.Stop) < 0 {
				t.exit = c.Open
			}
			t.mae = t.exit
		case reached:
			t.exit, t.outcome = p.Target, store.DemoHitTP
			if sign*(c.Open-p.Target) > 0 {
				t.exit = c.Open
			}
			t.mfe = t.exit
		case !running && j-i >= 48:
			t.exit, t.outcome = c.Close, store.DemoClosed
		default:
			continue
		}
		return t, true
	}
	return t, true
}

func barEnd(c market.Candle) time.Time { return c.Time.UTC().Add(time.Hour - time.Second) }

// tidy rounds a price to ref's first five digits, as a person would place it.
func tidy(v, ref float64) float64 {
	unit := math.Pow(10, math.Max(0, 4-math.Floor(math.Log10(ref))))
	return math.Round(v*unit) / unit
}

// writeGuest replaces the sample account's rows.
func (s *Server) writeGuest(bars map[string][]market.Candle, done []guestTrade, open *guestTrade, now time.Time) error {
	s.guestReady.Store(false) // until it is whole again
	if err := s.store.ClearOwner(guestOwner); err != nil {
		return err
	}
	if s.demo != nil {
		s.demo.Forget(guestOwner)
	}
	s.seedWatchlist(guestOwner, lang.Turkish)
	for _, sym := range []string{"binance:BTCUSDT", "binancef:XAUUSDT", "hl:XYZ100", "yahoo:EURUSD=X"} {
		if err := s.store.SetWatchFavorite(guestOwner, sym, true); err != nil {
			return err
		}
	}
	began := now.AddDate(0, 0, -guestDays)
	acct, err := s.store.ResetDemo(guestOwner, demoStart, began)
	if err != nil {
		return err
	}
	for _, t := range done {
		t.pos.DemoID = acct.ID
		p, err := s.store.OpenDemoPosition(t.pos, 0)
		if err != nil {
			return err
		}
		if _, err := s.store.CloseDemoPosition(guestOwner, p.ID, t.exit, t.outcome, t.exitAt, t.mae, t.mfe); err != nil {
			return err
		}
		if err := s.fileGuestTrade(p.JournalID, t.setup); err != nil {
			return err
		}
	}
	if open != nil {
		open.pos.MAE, open.pos.MFE, open.pos.DemoID = open.mae, open.mfe, acct.ID
		p, err := s.store.OpenDemoPosition(open.pos, 0)
		if err != nil {
			return err
		}
		if err := s.fileGuestTrade(p.JournalID, open.setup); err != nil {
			return err
		}
	}
	for sym, cs := range bars {
		if err := s.markGuestChart(sym, cs, now); err != nil {
			return err
		}
	}
	if err := s.guestProp(now); err != nil {
		return err
	}
	if err := s.store.SetPref(guestOwner, guestBuiltKey, guestBuilt{At: now.UTC()}, now); err != nil {
		return err
	}
	if s.demo != nil {
		if err := s.demo.Adopt(guestOwner); err != nil {
			return err
		}
	}
	s.alertsChanged()
	s.liveSymbolsChanged(guestOwner)
	log.Printf("örnek hesap kuruldu: %d kapanmış işlem, açık pozisyon: %t", len(done), open != nil)
	return nil
}

// fileGuestTrade fills the journal columns the demo account leaves empty.
func (s *Server) fileGuestTrade(id int64, setup string) error {
	t, err := s.store.JournalTrade(guestOwner, id)
	if err != nil {
		return err
	}
	t.Interval, t.Setup, t.RiskPct = "1h", setup, guestRisk*100
	t.RulesOK, t.Emotion, t.Overnight = "Evet", "Sakin", "Hayır"
	if !t.ExitTime.IsZero() && t.ExitTime.UTC().YearDay() != t.EntryTime.UTC().YearDay() {
		t.Overnight = "Evet"
	}
	t.Bias = "Bullish"
	if t.Side == "short" {
		t.Bias = "Bearish"
	}
	t.Note = "Örnek işlem: girişi bir kural seçti, sonucu gerçek mumlardan."
	if setup == setupFade {
		t.Note = "Örnek işlem: son altı saatin tersine girildi, sonucu gerçek mumlardan."
	}
	_, err = s.store.SaveJournalTrade(guestOwner, t)
	return err
}

// markGuestChart draws on a symbol what a trader would have there — the
// week's swing and its high — and arms alerts by it.
func (s *Server) markGuestChart(sym string, cs []market.Candle, now time.Time) error {
	week := cs
	if n := 5 * 24; len(week) > n {
		week = week[len(week)-n:]
	}
	lo, hi := 0, 0
	for i, c := range week {
		if c.Low < week[lo].Low {
			lo = i
		}
		if c.High > week[hi].High {
			hi = i
		}
	}
	last := week[len(week)-1].Close
	if hi == lo || !(last > 0) {
		return nil
	}
	point := func(i int, price float64) map[string]any {
		return map[string]any{"time": week[i].Time.Unix(), "price": tidy(price, last)}
	}
	a, b := point(lo, week[lo].Low), point(hi, week[hi].High)
	if hi < lo {
		a, b = b, a
	}
	draw := func(id, tool string, points ...map[string]any) error {
		data, err := json.Marshal(map[string]any{"points": points})
		if err != nil {
			return err
		}
		return s.store.PutDrawing(guestOwner, "", store.Drawing{ID: id, Symbol: sym, Interval: "1h", Tool: tool, Data: data})
	}
	// Gold gets the retracements; a line through the swing is enough on the
	// rest, the bands would cover the first chart a visitor sees.
	tool := "trend"
	if sym == "binancef:XAUUSDT" {
		tool = "fibRetracement"
	}
	if err := draw("ornek-salinim-"+sym, tool, a, b); err != nil {
		return err
	}
	if err := draw("ornek-tepe-"+sym, "horizontalRay", point(hi, week[hi].High)); err != nil {
		return err
	}
	alert := store.Alert{Owner: guestOwner, Symbol: sym, Kind: store.AlertPrice, Cond: store.CondUp,
		Price: tidy(math.Max(week[hi].High, last*1.004), last), Mode: store.ModeEvery, Note: "Haftanın tepesi", Active: true, Created: now}
	if _, err := s.store.AddAlert(alert); err != nil {
		return err
	}
	if sym != "binancef:XAUUSDT" {
		return nil
	}
	// One that has rung: a price the week's highest bar did trade through.
	alert.Price, alert.Mode, alert.Note = tidy((week[hi].High+week[hi].Low)/2, last), store.ModeOnce, "Direnç"
	alert.Created = week[0].Time
	id, err := s.store.AddAlert(alert)
	if err != nil {
		return err
	}
	if err := s.store.MarkAlertFired(id, week[hi].Time.Add(30*time.Minute), true); err != nil {
		return err
	}
	_, err = s.store.AddAlert(store.Alert{Owner: guestOwner, Symbol: sym, Kind: store.AlertLevel, Level: "pdl", Cond: store.CondSweep,
		Mode: store.ModeEvery, Note: "Dünün dibi alınırsa", Active: true, Created: now})
	return err
}

// guestProp puts the sample under a prop firm's rules, at its demo balance.
func (s *Server) guestProp(now time.Time) error {
	acct, err := s.store.DemoAccountOf(guestOwner)
	if err != nil {
		return err
	}
	preset := s.presetOf("FTMO", "2-Step")
	if preset == nil {
		return errors.New("örnek hesabın prop programı listede yok")
	}
	p, err := s.store.SaveProp(guestOwner, preset.At(0, 100000))
	if err != nil {
		return fmt.Errorf("prop profili: %w", err)
	}
	a, err := prop.Anchor(p, nil, acct.Balance, 0, 0, now)
	if err != nil {
		return err
	}
	return s.store.SetPref(guestOwner, propAccountKey, a, now)
}

// guestCheck is the visitors' line on the Sistem page, the sample's age with it.
func (s *Server) guestCheck(now time.Time) health.Check {
	c := health.Check{Key: "guest", Group: health.GroupAccounts, Name: "Hesap açmadan deneme", State: health.Off, Detail: "kapalı"}
	if s.sessions == nil || !s.guestsOn.Load() {
		return c
	}
	c.State, c.Detail = health.OK, fmt.Sprintf("%d ziyaretçi içeride (en çok %d)", s.sessions.guests.count(s.sessions.now()), maxGuests)
	if !s.guestReady.Load() {
		c.Detail += " · örnek hesap henüz kurulmadı"
		return c
	}
	var b guestBuilt
	if err := s.store.Pref(guestOwner, guestBuiltKey, &b); err == nil {
		c.Detail += " · örnek hesap " + health.Ago(now.Sub(b.At)) + " önce kuruldu"
		if now.Sub(b.At) > 2*guestRefresh {
			c.State, c.Err = health.Warn, "örnek veri iki gündür yenilenemedi; mumlar okunamıyor olabilir"
		}
	}
	return c
}
