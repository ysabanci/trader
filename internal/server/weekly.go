package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trader/internal/journal"
	"trader/internal/notify"
	"trader/internal/store"
)

// The week in a message: on Sunday evening an account that has Telegram and
// closed a trade that week is told how it went, in the figures its Journal has
// (journal.WeekFrom). It is the one look back that asks for no visit.

const (
	// weeklyHour is when it goes out, Istanbul time. A server that was down then
	// still sends it until midnight; on Monday it is no longer this week's.
	weeklyHour  = 20
	weeklyEvery = 5 * time.Minute
	// weeklySent keeps the Monday of the last week told, so that a restart does
	// not tell it twice; weeklyOff that the account wants none.
	weeklySent = "weekly.sent"
	weeklyOff  = "weekly.off"
)

// RunWeekly sends the week's messages until ctx ends.
func (s *Server) RunWeekly(ctx context.Context) {
	if s.tg == nil {
		return
	}
	t := time.NewTicker(weeklyEvery)
	defer t.Stop()
	for {
		s.tellWeeks(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// tellWeeks sends the week's message to each account that is due one now.
func (s *Server) tellWeeks(now time.Time) {
	local := now.In(botZone)
	if local.Weekday() != time.Sunday || local.Hour() < weeklyHour {
		return
	}
	monday := journal.WeekStart(now)
	week := monday.Format("2006-01-02")
	for _, own := range s.TelegramOwners() {
		var sent string
		if err := s.store.Pref(own, weeklySent, &sent); err != nil && !errors.Is(err, store.ErrNoPref) {
			log.Printf("haftalık özet: %s okunamadı: %v", own, err)
			continue
		}
		if sent == week || !s.weeklyOn(own) {
			continue
		}
		text, err := s.weekText(own, monday)
		if err != nil {
			log.Printf("haftalık özet: %s: %v", own, err)
			continue
		}
		if text == "" {
			continue // nothing closed yet; one before midnight still counts
		}
		// Marked before it is sent: told once at most, whatever happens next.
		if err := s.store.SetPref(own, weeklySent, week, now); err != nil {
			log.Printf("haftalık özet: %s yazılamadı: %v", own, err)
			continue
		}
		s.tellTelegram(own, notify.KindWeek, text)
	}
}

// weekText is an account's message for the week from monday, "" when it closed
// no trade in it.
func (s *Server) weekText(own string, monday time.Time) (string, error) {
	trades, err := s.store.JournalTrades(own, store.JournalQuery{})
	if err != nil {
		return "", err
	}
	b := defaultBookSettings()
	if err := s.store.Pref(own, bookSettingsKey, &b); err != nil && !errors.Is(err, store.ErrNoPref) {
		return "", err
	}
	this := journal.WeekFrom(trades, monday, b.BreakevenR)
	if this.Trades == 0 {
		return "", nil
	}
	return weekMessage(this, journal.WeekFrom(trades, monday.AddDate(0, 0, -7), b.BreakevenR), monday), nil
}

// weekMessage writes the week in at most six lines. Its parts stand between
// dots, each a sentence the dictionary knows (lang.Dict.Say).
func weekMessage(w, before journal.Week, monday time.Time) string {
	unit := "$"
	if w.Priced == 0 {
		unit = "R"
	}
	total := func(w journal.Week) string {
		var parts []string
		if w.Priced > 0 {
			parts = append(parts, plusMinus(w.PnL, "$"))
		}
		if w.Scored > 0 {
			parts = append(parts, plusMinus(w.R, "R"))
		}
		return strings.Join(parts, " · ")
	}
	count := func(w journal.Week) string {
		text := fmt.Sprintf("%d işlem", w.Trades)
		if rate, ok := w.Rate(); ok {
			text += " · " + fmt.Sprintf("kazanma oranı %d%%", int(math.Round(rate*100)))
		}
		return text
	}
	lines := []string{
		"📒 Haftan · " + monday.Format("02.01") + "–" + monday.AddDate(0, 0, 6).Format("02.01"),
		count(w),
	}
	if t := total(w); t != "" {
		lines = append(lines, "Net "+t)
	}
	if n := len(w.Symbols); n > 1 {
		best, worst := w.Symbols[0], w.Symbols[n-1]
		var parts []string
		if best.Made > 0 {
			parts = append(parts, fmt.Sprintf("en iyi sembol %s %s", notify.Symbol(best.Key), plusMinus(best.Made, unit)))
		}
		if worst.Made < 0 {
			parts = append(parts, fmt.Sprintf("en kötü sembol %s %s", notify.Symbol(worst.Key), plusMinus(worst.Made, unit)))
		}
		if len(parts) > 0 {
			lines = append(lines, strings.Join(parts, " · "))
		}
	}
	if n := len(w.Hours); n > 0 && w.Hours[n-1].Made < 0 {
		worst := w.Hours[n-1]
		h, _ := strconv.Atoi(worst.Key)
		at := fmt.Sprintf("%02d:00–%02d:00", h, (h+1)%24)
		lines = append(lines, fmt.Sprintf("en çok kaybettiren saat %s", at)+" · "+plusMinus(worst.Made, unit))
	}
	if before.Trades == 0 {
		lines = append(lines, "geçen hafta işlem yoktu")
	} else {
		line := "geçen hafta"
		if t := total(before); t != "" {
			line += " · " + t
		}
		lines = append(lines, line+" · "+count(before))
	}
	return strings.Join(lines, "\n")
}

// plusMinus is a sum with its sign, as the demo's messages write theirs.
func plusMinus(v float64, unit string) string {
	switch {
	case math.Abs(v) < 0.005:
		return "0.00" + unit
	case v < 0:
		return fmt.Sprintf("−%.2f%s", -v, unit)
	}
	return fmt.Sprintf("+%.2f%s", v, unit)
}

// weeklyOn reports whether an account wants the week's message: until it says
// no, it does.
func (s *Server) weeklyOn(own string) bool {
	var off bool
	if err := s.store.Pref(own, weeklyOff, &off); err != nil && !errors.Is(err, store.ErrNoPref) {
		log.Printf("haftalık özet: %s okunamadı: %v", own, err)
		return false
	}
	return !off
}

// telegramWeekly turns the week's message on or off for the account.
func (s *Server) telegramWeekly(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On bool `json:"on"`
	}
	if err := decode(w, r, &req, 1<<8); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetPref(owner(r), weeklyOff, !req.On, time.Now()); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.telegramLinkState(r))
}
