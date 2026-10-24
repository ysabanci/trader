package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// calendarSchema holds the economic calendar and per-account preferences.
//
// Events are the same for everybody — a CPI release does not belong to an
// account — so they are stored once; what an account chooses to watch lives in
// user_prefs. That table is a plain key/value store per account, for settings
// that are a handful of fields and would each otherwise need a table of their
// own.
const calendarSchema = `
CREATE TABLE IF NOT EXISTS calendar_events (
  id        TEXT PRIMARY KEY,
  time      INTEGER NOT NULL,
  currency  TEXT NOT NULL,
  title     TEXT NOT NULL,
  impact    TEXT NOT NULL,
  forecast  TEXT NOT NULL DEFAULT '',
  previous  TEXT NOT NULL DEFAULT '',
  url       TEXT NOT NULL DEFAULT '',
  all_day   INTEGER NOT NULL DEFAULT 0,
  tentative INTEGER NOT NULL DEFAULT 0,
  updated   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS calendar_events_time ON calendar_events (time);

CREATE TABLE IF NOT EXISTS user_prefs (
  owner   TEXT NOT NULL,
  key     TEXT NOT NULL,
  value   TEXT NOT NULL,
  updated INTEGER NOT NULL,
  PRIMARY KEY (owner, key)
);
`

// Impact levels, in the order a filter widens through them.
const (
	ImpactHigh    = "high"
	ImpactMedium  = "medium"
	ImpactLow     = "low"
	ImpactHoliday = "holiday"
)

// CalendarEvent is one scheduled release or speech.
type CalendarEvent struct {
	ID       string    `json:"id"`
	Time     time.Time `json:"time"`
	Currency string    `json:"currency"`
	Title    string    `json:"title"`
	Impact   string    `json:"impact"`
	Forecast string    `json:"forecast"`
	Previous string    `json:"previous"`
	URL      string    `json:"url"`
	// AllDay and Tentative events have a date but no moment: Time is that
	// day's midnight UTC, and nothing may count down to it.
	AllDay    bool `json:"allDay"`
	Tentative bool `json:"tentative"`
}

// Timed reports whether the event has a moment a countdown can aim at.
func (e CalendarEvent) Timed() bool { return !e.AllDay && !e.Tentative }

// ReplaceCalendar stores one download of the calendar.
//
// A download is the whole week as the source now sees it, so whatever was
// stored for that span and is missing from it was moved or withdrawn: the span
// is cleared before the new rows go in. Rows outside it — earlier weeks — stay.
func (s *Store) ReplaceCalendar(events []CalendarEvent, now time.Time) error {
	if len(events) == 0 {
		return nil
	}
	from, to := events[0].Time, events[0].Time
	for _, e := range events[1:] {
		if e.Time.Before(from) {
			from = e.Time
		}
		if e.Time.After(to) {
			to = e.Time
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM calendar_events WHERE time BETWEEN ? AND ?`,
		from.UnixMilli(), to.UnixMilli()); err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT OR REPLACE INTO calendar_events
		(id, time, currency, title, impact, forecast, previous, url, all_day, tentative, updated)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, e := range events {
		if _, err := stmt.Exec(e.ID, e.Time.UnixMilli(), e.Currency, e.Title, e.Impact,
			e.Forecast, e.Previous, e.URL, boolInt(e.AllDay), boolInt(e.Tentative), now.UnixMilli()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CalendarEvents returns the events in [from, to), earliest first.
func (s *Store) CalendarEvents(from, to time.Time) ([]CalendarEvent, error) {
	rows, err := s.db.Query(`SELECT id, time, currency, title, impact, forecast, previous, url, all_day, tentative
		FROM calendar_events WHERE time >= ? AND time < ? ORDER BY time, currency, title`,
		from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CalendarEvent{}
	for rows.Next() {
		var e CalendarEvent
		var ms int64
		var allDay, tentative int
		if err := rows.Scan(&e.ID, &ms, &e.Currency, &e.Title, &e.Impact, &e.Forecast,
			&e.Previous, &e.URL, &allDay, &tentative); err != nil {
			return nil, err
		}
		e.Time = time.UnixMilli(ms).UTC()
		e.AllDay, e.Tentative = allDay == 1, tentative == 1
		out = append(out, e)
	}
	return out, rows.Err()
}

// CalendarUpdated is when the calendar was last downloaded, zero if never.
func (s *Store) CalendarUpdated() (time.Time, error) {
	var ms sql.NullInt64
	if err := s.db.QueryRow(`SELECT MAX(updated) FROM calendar_events`).Scan(&ms); err != nil {
		return time.Time{}, err
	}
	if !ms.Valid {
		return time.Time{}, nil
	}
	return time.UnixMilli(ms.Int64).UTC(), nil
}

// PruneCalendar drops events older than keep.
func (s *Store) PruneCalendar(now time.Time, keep time.Duration) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM calendar_events WHERE time < ?`, now.Add(-keep).UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

/* ── preferences ────────────────────────────────────────────────────────── */

// ErrNoPref is returned for a key the account never saved.
var ErrNoPref = errors.New("ayar yok")

// maxPrefBytes bounds one stored value; preferences are a few fields, never a
// document.
const maxPrefBytes = 16 << 10

// Pref reads one preference into dst. A key never saved answers ErrNoPref and
// leaves dst alone, so a caller can fill it with defaults first.
func (s *Store) Pref(owner, key string, dst any) error {
	var raw string
	err := s.db.QueryRow(`SELECT value FROM user_prefs WHERE owner=? AND key=?`, owner, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoPref
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), dst)
}

// SetPref saves one preference.
func (s *Store) SetPref(owner, key string, v any, now time.Time) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(raw) > maxPrefBytes {
		return fmt.Errorf("ayar çok büyük")
	}
	_, err = s.db.Exec(`INSERT INTO user_prefs (owner, key, value, updated) VALUES (?,?,?,?)
		ON CONFLICT (owner, key) DO UPDATE SET value=excluded.value, updated=excluded.updated`,
		owner, key, string(raw), now.UnixMilli())
	return err
}

// DeletePref forgets one preference.
func (s *Store) DeletePref(owner, key string) error {
	_, err := s.db.Exec(`DELETE FROM user_prefs WHERE owner=? AND key=?`, owner, key)
	return err
}

// UserByOwner resolves an owner key ("user:<id>") to its account.
func (s *Store) UserByOwner(owner string) (User, error) {
	id, ok := strings.CutPrefix(owner, "user:")
	if !ok {
		return User{}, ErrUserNotFound
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return User{}, ErrUserNotFound
	}
	return s.UserByID(n)
}
