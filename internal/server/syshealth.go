package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"trader/internal/health"
)

// The administrator's Sistem page: how each part of the service last fared.
// Most lines come from the board the parts report to as they work (news,
// Telegram, mail, push, backups, the poller); the rest are read here, at the
// moment of asking: the build, server errors, the live streams, the
// calendar, the off-site backup, pending sign-ups and armed alerts.

// PushHealthKey is push's line on the Sistem page.
const PushHealthKey = "push"

// SetHealth gives the server the board the parts report to. Without one the
// page shows only what it reads itself. Call it before serving.
func (s *Server) SetHealth(b *health.Board) {
	s.board = b
}

// SetOffsite names the directory the off-site backup job leaves its result
// in: offsite-ok after an upload (the object's name, its time the upload's),
// offsite-err after a failure (the message). The job runs as root, apart
// from the service, so these files are all the service can know of it.
func (s *Server) SetOffsite(dir string) {
	s.offsiteDir = dir
}

// offsiteStale: the job runs daily; a day and a half without an upload is a
// missed one.
const offsiteStale = 36 * time.Hour

func (s *Server) offsiteCheck(now time.Time) health.Check {
	c := health.Check{Key: "offsite", Group: health.GroupServer, Name: "Dış yedek", State: health.Unknown}
	if s.offsiteDir == "" {
		c.State, c.Detail = health.Off, "kurulu değil"
		return c
	}
	if fi, err := os.Stat(filepath.Join(s.offsiteDir, "offsite-ok")); err == nil {
		c.LastOK = fi.ModTime().UTC()
		b, _ := os.ReadFile(filepath.Join(s.offsiteDir, "offsite-ok"))
		c.Detail = strings.TrimSpace(string(b))
		c.State = health.OK
		if now.Sub(c.LastOK) > offsiteStale {
			c.State, c.Err = health.Fail, "son yükleme "+health.Ago(now.Sub(c.LastOK))+" önce"
		}
	}
	if fi, err := os.Stat(filepath.Join(s.offsiteDir, "offsite-err")); err == nil && fi.ModTime().After(c.LastOK) {
		b, _ := os.ReadFile(filepath.Join(s.offsiteDir, "offsite-err"))
		c.State, c.LastErr, c.Err = health.Fail, fi.ModTime().UTC(), strings.TrimSpace(string(b))
	}
	if c.State == health.Unknown {
		// Neither file: the job is not installed here, or has not run yet.
		c.State, c.Detail = health.Off, "sonuç yok — kurulu değil ya da henüz çalışmadı"
	}
	return c
}

// serverErrors counts the 5xx answers of the last day, by hour.
type serverErrors struct {
	mu     sync.Mutex
	hours  [24]struct{ hour, n int64 }
	last   string
	lastAt time.Time
}

func (e *serverErrors) add(now time.Time, what string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	h := now.Unix() / 3600
	b := &e.hours[h%24]
	if b.hour != h {
		b.hour, b.n = h, 0
	}
	b.n++
	e.last, e.lastAt = what, now
}

func (e *serverErrors) check(now time.Time) health.Check {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := health.Check{Key: "errors", Group: health.GroupServer, Name: "Sunucu hataları (5xx)", State: health.OK}
	h := now.Unix() / 3600
	var n int64
	for _, b := range e.hours {
		if b.hour > h-24 {
			n += b.n
		}
	}
	if n == 0 {
		c.Detail = "son 24 saatte yok"
		return c
	}
	c.State, c.LastErr = health.Warn, e.lastAt
	c.Err = fmt.Sprintf("son 24 saatte %d · en son %s", n, e.last)
	return c
}

func (s *Server) adminHealth(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if requireAdmin(w, r) == nil {
		return
	}
	now := time.Now().UTC()
	writeJSON(w, http.StatusOK, map[string]any{"time": now, "groups": s.healthGroups(now)})
}

// healthGroup is one group of the Sistem page.
type healthGroup struct {
	Name   string         `json:"name"`
	Checks []health.Check `json:"checks"`
}

// healthGroups is every line of the Sistem page, grouped, in its order.
func (s *Server) healthGroups(now time.Time) []healthGroup {
	groups := map[string][]health.Check{}
	add := func(c health.Check) { groups[c.Group] = append(groups[c.Group], c) }

	add(health.Check{Key: "build", Group: health.GroupServer, Name: "Sürüm", State: health.OK,
		Detail: fmt.Sprintf("v%s · %s · %s önce açıldı", Version, Build, health.Ago(now.Sub(s.started)))})
	add(s.errs.check(now))
	board := s.board.Snapshot()
	fromBoard := func(keep func(group string) bool) {
		for _, c := range board {
			if keep(c.Group) {
				add(c)
			}
		}
	}
	fromBoard(func(g string) bool { return g == health.GroupServer })
	add(s.offsiteCheck(now))

	if s.hub != nil {
		for _, st := range s.hub.Statuses() {
			if st.Source == "poller" {
				continue // the board's own line says more: which symbol failed
			}
			c := health.Check{Key: "stream:" + st.Source, Group: health.GroupData, Name: streamName(st.Source), Detail: st.Detail}
			if st.Connected {
				c.State = health.OK
				if !st.Since.IsZero() {
					c.Detail = strings.TrimPrefix(c.Detail+" · ", " · ") + "bağlantı " + health.Ago(now.Sub(st.Since)) + " önce kuruldu"
				}
			} else {
				c.State, c.LastErr, c.Err, c.Detail = health.Fail, st.Since, st.Detail, ""
			}
			add(c)
		}
	}
	fromBoard(func(g string) bool { return g == health.GroupData })
	if s.calendar != nil {
		add(calendarCheck(s.calendar.Status, now))
	}
	if s.propWatch != nil {
		add(s.propWatch.Health(now))
	}

	fromBoard(func(g string) bool { return g != health.GroupServer && g != health.GroupData })

	pending := health.Check{Key: "registrations", Group: health.GroupAccounts, Name: "Kayıt istekleri", State: health.OK, Detail: "bekleyen yok"}
	if list, err := s.store.PendingRegistrations(); err != nil {
		pending.State, pending.Err = health.Fail, err.Error()
	} else if len(list) > 0 {
		pending.State, pending.Err = health.Warn, fmt.Sprintf("%d başvuru onay bekliyor", len(list))
	}
	add(pending)
	armed := health.Check{Key: "alerts", Group: health.GroupAccounts, Name: "Alarmlar", State: health.OK}
	if n, last, err := s.store.AlertStats(); err != nil {
		armed.State, armed.Err = health.Fail, err.Error()
	} else {
		armed.Detail = fmt.Sprintf("%d kurulu", n)
		if !last.IsZero() {
			armed.Detail += " · son tetik " + health.Ago(now.Sub(last)) + " önce"
		}
	}
	add(armed)
	add(s.guestCheck(now))

	out := []healthGroup{}
	for _, g := range health.Groups {
		if len(groups[g]) > 0 {
			out = append(out, healthGroup{g, groups[g]})
		}
	}
	return out
}

// calendarStale: the calendar is read hourly and retried every ten minutes;
// six hours without a good read is more than a passing refusal.
const calendarStale = 6 * time.Hour

func calendarCheck(status func() (time.Time, string), now time.Time) health.Check {
	updated, lastErr := status()
	c := health.Check{Key: "calendar", Group: health.GroupData, Name: "Ekonomik takvim", LastOK: updated, State: health.OK}
	switch {
	case updated.IsZero() && lastErr == "":
		c.State, c.Detail = health.Unknown, "henüz okunmadı"
	case updated.IsZero() || now.Sub(updated) > calendarStale:
		c.State, c.Err = health.Fail, lastErr
		if !updated.IsZero() {
			age := "son okuma " + health.Ago(now.Sub(updated)) + " önce"
			if lastErr != "" {
				age = lastErr + " · " + age
			}
			c.Err = age
		}
	case lastErr != "":
		c.State, c.Err = health.Warn, lastErr
	}
	return c
}

func streamName(source string) string {
	switch source {
	case "binance":
		return "Binance spot akışı"
	case "binancef":
		return "Binance vadeli akışı"
	}
	return source
}
