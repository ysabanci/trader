package server

import (
	"log"
	"net/http"
	"time"

	"trader/internal/calendar"
)

// SetCalendar attaches the calendar downloader, whose state the page shows.
func (s *Server) SetCalendar(c *calendar.Collector) { s.calendar = c }

func (s *Server) routeCalendar(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/calendar", s.calendarList)
	mux.HandleFunc("POST /api/calendar/prefs", s.calendarPrefs)
}

// calendarSpan is how far either side of now the page is sent. The source
// publishes one week at a time, so ahead there is at most the rest of it;
// behind, a week is enough to read the chart lines of recent releases.
const calendarSpan = 8 * 24 * time.Hour

// calendarList sends every stored event near now — all grades, all
// currencies — with the account's settings: the page filters, so changing a
// filter does not need the server.
func (s *Server) calendarList(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	events, err := s.store.CalendarEvents(now.Add(-calendarSpan), now.Add(calendarSpan))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var updated time.Time
	var lastErr string
	if s.calendar != nil {
		updated, lastErr = s.calendar.Status()
	} else {
		updated, _ = s.store.CalendarUpdated()
	}
	res := map[string]any{
		"events":     events,
		"prefs":      calendar.Load(s.store, owner(r)),
		"currencies": calendar.Currencies,
		"source":     calendar.Source,
		"error":      lastErr,
		"telegram":   s.TelegramReaches(owner(r)),
		"phone":      s.Reaches(owner(r)),
	}
	if !updated.IsZero() {
		res["updated"] = updated
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) calendarPrefs(w http.ResponseWriter, r *http.Request) {
	var p calendar.Prefs
	if err := decode(w, r, &p, 1<<12); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := p.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetPref(owner(r), calendar.PrefKey, p, time.Now()); err != nil {
		log.Printf("calendar: ayar yazılamadı: %v", err)
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
