package demo

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"trader/internal/prop"
	"trader/internal/store"
)

// stretch is one evaluation's share of the trades of a free demo: where it
// stands, and the positions that are its.
type stretch struct {
	trial
	trades []store.DemoPosition
}

// replay holds trades, open ones among them, to rules in the order they were
// made, as if the demo had been run under them. One that passes or fails ends
// there and the next trade begins another.
//
// It judges only when nothing is open, and what a trade stood at in the meantime
// only when it was the one open: of several together only the closes are known,
// not what they were worth at any one moment.
func replay(like store.DemoAccount, trades []store.DemoPosition) ([]*stretch, error) {
	trades = slices.Clone(trades)
	slices.SortStableFunc(trades, func(a, b store.DemoPosition) int {
		return cmp.Or(a.EntryTime.Compare(b.EntryTime), cmp.Compare(a.ID, b.ID))
	})
	var out []*stretch
	var cur *stretch
	for len(trades) > 0 {
		// What was open together: up to the first trade begun after all the ones
		// before it had closed. One still open never lets it end.
		n, flat, end := 0, true, time.Time{}
		for n < len(trades) && (n == 0 || !flat || trades[n].EntryTime.Before(end)) {
			if x := trades[n].ExitTime; x == nil {
				flat = false
			} else if x.After(end) {
				end = *x
			}
			n++
		}
		group := trades[:n]
		trades = trades[n:]
		if cur == nil {
			a := like
			a.Balance, a.Peak, a.State, a.Created = a.Start, a.Start, store.DemoRunning, group[0].EntryTime
			cur = &stretch{trial: trial{a: a}}
			out = append(out, cur)
		}
		cur.trades = append(cur.trades, group...)
		rule, err := cur.take(group)
		if err != nil {
			return nil, err
		}
		if !flat {
			break
		}
		if rule == "" {
			rule = cur.weigh(cur.a.Balance, end)
		}
		if rule == store.DemoDailyLoss && cur.a.Rules.DailyPauses {
			rule = "" // it stopped that day, and went on with the next
		}
		if rule != "" {
			cur.a.State, cur.a.Reason, cur.a.Ended = store.DemoFailed, rule, &end
			cur = nil
			continue
		}
		if !cur.a.Rules.TargetMet(cur.a.Balance) {
			continue
		}
		got, err := Progress(cur.a.Rules, cur.a.Balance, cur.trades)
		if err != nil {
			return nil, err
		}
		if got.Passed {
			cur.a.State, cur.a.Ended = store.DemoPassed, &end
			cur = nil
		}
	}
	return out, nil
}

// take books what group's closes made, the firm's days turning on the way, and
// says which limit was broken while a trade was open on its own.
func (s *stretch) take(group []store.DemoPosition) (string, error) {
	closed := slices.DeleteFunc(slices.Clone(group), func(p store.DemoPosition) bool { return p.ExitTime == nil })
	slices.SortStableFunc(closed, func(a, b store.DemoPosition) int { return a.ExitTime.Compare(*b.ExitTime) })
	for _, p := range group {
		if p.ExitTime == nil {
			s.a.Balance += p.Realized // the part of it already taken
		}
	}
	rule := ""
	for _, p := range closed {
		key, _, _, err := s.a.Rules.DayOf(*p.ExitTime)
		if err != nil {
			return "", err
		}
		if key > s.a.DayKey {
			s.a.DayKey, s.a.DayStart = key, s.a.Balance
			if s.a.Rules.MaxLossMode == prop.TrailingEOD {
				s.a.Peak = max(s.a.Peak, s.a.Balance)
			}
		}
		if len(group) == 1 && p.MAE > 0 && p.ClosedLots == 0 {
			entered, _, _, err := s.a.Rules.DayOf(p.EntryTime)
			if err != nil {
				return "", err
			}
			rule = s.broken(s.a.Balance+p.PnLAt(p.MAE, *p.ExitTime), entered == key)
		}
		s.a.Balance += p.PnL
	}
	return rule, nil
}

// Count makes evaluations of owner's free demo: its trades so far are held to
// like's rules, as many evaluations as they passed or failed, and what is still
// open goes on in the last. The free demo gives way to them.
func (e *Engine) Count(owner string, like store.DemoAccount) ([]store.DemoAccount, error) {
	e.deal.Lock()
	defer e.deal.Unlock()
	free, err := e.store.FreeDemo(owner)
	switch {
	case errors.Is(err, store.ErrNoDemo):
		return nil, errors.New("sayılacak serbest demo yok")
	case err != nil:
		return nil, err
	case free.Start != like.Start:
		return nil, fmt.Errorf("serbest demon %.0f $ ile başladı; aynı boyutu seç", free.Start)
	}
	trades, err := e.store.DemoTradesOf(free.ID)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	trades = append(trades, e.positionsLocked(free.ID)...)
	e.mu.Unlock()
	if len(trades) == 0 {
		return nil, errors.New("serbest demoda sayılacak işlem yok")
	}
	runs, err := replay(like, trades)
	if err != nil {
		return nil, err
	}
	made := 0.0
	parts := make([]store.DemoPart, len(runs))
	for i, r := range runs {
		made += r.a.Balance - r.a.Start
		parts[i].Account = r.a
		for _, p := range r.trades {
			parts[i].Positions = append(parts[i].Positions, p.ID)
		}
	}
	// Every trade is in one of them, and nothing else ever moved the balance.
	if math.Abs(made-(free.Balance-free.Start)) > 0.01 {
		return nil, fmt.Errorf("işlemler bakiyeyi tutmuyor (%.2f / %.2f); sayılmadı", made, free.Balance-free.Start)
	}
	done, err := e.store.DivideDemo(free, parts, e.now())
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	of := map[int64]int64{}
	for i, part := range parts {
		for _, id := range part.Positions {
			of[id] = done[i].ID
		}
	}
	for _, list := range e.open {
		for i := range list {
			if id, ok := of[list[i].ID]; ok {
				list[i].DemoID = id
			}
		}
	}
	last := done[len(done)-1]
	if last.State == store.DemoRunning {
		for _, list := range e.orders {
			for i := range list {
				if list[i].DemoID == free.ID {
					list[i].DemoID = last.ID
				}
			}
		}
		e.trials[last.ID] = &trial{a: last}
	} else {
		e.dropOrdersOfLocked(free.ID)
	}
	e.mu.Unlock()
	e.tellPages(owner, map[string]any{"event": "counted", "demo": last.ID})
	return done, nil
}
