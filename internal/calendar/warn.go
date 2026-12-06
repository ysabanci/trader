package calendar

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"
	_ "time/tzdata" // the message clock must resolve on a host without zoneinfo

	"trader/internal/notify"
	"trader/internal/store"
)

// Notifier delivers a message to the phone (Telegram).
type Notifier interface {
	// Tell sends an account's message where it reads it, and reports
	// whether it went anywhere.
	Tell(owner, kind, text string) bool
}

// warnedKey records, per account, the last release a warning went out for.
// Releases are warned in time order, so one timestamp says which are done, and
// keeping it in the database means a restart inside the lead time does not
// send the same warning twice.
const warnedKey = "calendar.warned"

// checkEvery is how often the warner looks ahead. A warning lands within this
// much of its lead time.
const checkEvery = 20 * time.Second

// Warner sends a Telegram message a few minutes before each release an
// account counts down to. The page counts down on its own; this is for the
// moments nobody is looking at it.
type Warner struct {
	store *store.Store
	tg    Notifier
	// owners lists the accounts whose warnings may go to the configured chat,
	// which belongs to one person.
	owners func() []string
	now    func() time.Time
	loc    *time.Location
}

// NewWarner returns a warner; it does nothing without a notifier.
func NewWarner(st *store.Store, tg Notifier, owners func() []string) *Warner {
	loc, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		loc = time.UTC
	}
	return &Warner{store: st, tg: tg, owners: owners, now: time.Now, loc: loc}
}

// Run checks until ctx ends.
func (w *Warner) Run(ctx context.Context) {
	if w.tg == nil || w.owners == nil {
		return
	}
	t := time.NewTicker(checkEvery)
	defer t.Stop()
	for {
		w.Check()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Check sends whatever warnings are due now.
func (w *Warner) Check() {
	if w.tg == nil {
		return
	}
	now := w.now()
	events, err := w.store.CalendarEvents(now, now.Add(241*time.Minute))
	if err != nil {
		log.Printf("calendar: uyarı için okunamadı: %v", err)
		return
	}
	if len(events) == 0 {
		return
	}
	for _, owner := range w.owners() {
		p := Load(w.store, owner)
		if !p.Telegram || p.LeadMin == 0 {
			continue
		}
		var last int64
		_ = w.store.Pref(owner, warnedKey, &last)
		for _, g := range p.Upcoming(events, now, now.Add(time.Duration(p.LeadMin)*time.Minute)) {
			if g.Time.UnixMilli() <= last {
				continue
			}
			w.tg.Tell(owner, notify.KindNews, Message(g, p, now, w.loc))
			last = g.Time.UnixMilli()
			if err := w.store.SetPref(owner, warnedKey, last, now); err != nil {
				log.Printf("calendar: uyarı kaydı yazılamadı: %v", err)
			}
		}
	}
}

// Message is the warning for one moment's releases.
func Message(g Group, p Prefs, now time.Time, loc *time.Location) string {
	mins := int(math.Ceil(g.Time.Sub(now).Minutes()))
	clock := g.Time.In(loc).Format("15:04")
	var b strings.Builder
	fmt.Fprintf(&b, "📅 %d dk sonra haber · %s (TR)\n", mins, clock)
	for _, e := range g.Events {
		dot := "🔴"
		if e.Impact == store.ImpactMedium {
			dot = "🟠"
		}
		fmt.Fprintf(&b, "%s %s · %s", dot, e.Currency, e.Title)
		var extra []string
		if e.Forecast != "" {
			extra = append(extra, "tahmin "+e.Forecast)
		}
		if e.Previous != "" {
			extra = append(extra, "önceki "+e.Previous)
		}
		if len(extra) > 0 {
			b.WriteString(" — " + strings.Join(extra, " · "))
		}
		b.WriteByte('\n')
	}
	if p.WindowMin > 0 {
		w := time.Duration(p.WindowMin) * time.Minute
		fmt.Fprintf(&b, "⛔ İşlem açma: %s–%s", g.Time.Add(-w).In(loc).Format("15:04"), g.Time.Add(w).In(loc).Format("15:04"))
	}
	return strings.TrimRight(b.String(), "\n")
}
