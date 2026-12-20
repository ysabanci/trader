package store

import "time"

// activitySchema holds which days each account used the panel: what the
// administrator's Kullanıcılar page reads (server/returns.go). A day and
// nothing else — not when, not from where, not what was looked at. The sign-in
// log cannot say it: a session lasts a week, and the days it covers leave no
// line there.
//
// guest_visits counts how often the sample account was opened, with nothing
// about who did.
const activitySchema = `
CREATE TABLE IF NOT EXISTS activity (
  owner  TEXT NOT NULL,
  day    TEXT NOT NULL,
  PRIMARY KEY (owner, day)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS guest_visits (
  day  TEXT PRIMARY KEY,
  n    INTEGER NOT NULL
) WITHOUT ROWID;
`

// DayFormat is how a day is stored.
const DayFormat = "2006-01-02"

// LogActivity records that owner used the panel on day.
func (s *Store) LogActivity(owner, day string) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO activity (owner, day) VALUES (?, ?)`, owner, day)
	return err
}

// Activity is every account's days, earliest first.
func (s *Store) Activity() (map[string][]string, error) {
	rows, err := s.db.Query(`SELECT owner, day FROM activity ORDER BY day`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var owner, day string
		if err := rows.Scan(&owner, &day); err != nil {
			return nil, err
		}
		out[owner] = append(out[owner], day)
	}
	return out, rows.Err()
}

// CountGuest adds one to day's openings of the sample account.
func (s *Store) CountGuest(day string) error {
	_, err := s.db.Exec(`INSERT INTO guest_visits (day, n) VALUES (?, 1) ON CONFLICT (day) DO UPDATE SET n = n + 1`, day)
	return err
}

// GuestVisits is how often the sample account was opened from day on.
func (s *Store) GuestVisits(day string) (n int, err error) {
	err = s.db.QueryRow(`SELECT COALESCE(SUM(n), 0) FROM guest_visits WHERE day >= ?`, day).Scan(&n)
	return n, err
}

// PruneActivity drops the days older than keep.
func (s *Store) PruneActivity(now time.Time, keep time.Duration) error {
	day := now.Add(-keep).UTC().Format(DayFormat)
	for _, q := range []string{`DELETE FROM activity WHERE day < ?`, `DELETE FROM guest_visits WHERE day < ?`} {
		if _, err := s.db.Exec(q, day); err != nil {
			return err
		}
	}
	return nil
}

// AccountUse is how much of the panel an account has taken up.
type AccountUse struct {
	Alerts   int  `json:"alerts"`
	Trades   int  `json:"trades"` // journal rows, the demo account's included
	Telegram bool `json:"telegram"`
}

// AccountsUse is AccountUse by owner.
func (s *Store) AccountsUse() (map[string]AccountUse, error) {
	out := map[string]AccountUse{}
	for _, c := range []struct {
		q   string
		set func(*AccountUse, int)
	}{
		{`SELECT owner, COUNT(*) FROM alerts GROUP BY owner`, func(u *AccountUse, n int) { u.Alerts = n }},
		{`SELECT owner, COUNT(*) FROM journal_trades GROUP BY owner`, func(u *AccountUse, n int) { u.Trades = n }},
		{`SELECT owner, COUNT(*) FROM telegram_links GROUP BY owner`, func(u *AccountUse, n int) { u.Telegram = n > 0 }},
	} {
		rows, err := s.db.Query(c.q)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var owner string
			var n int
			if err := rows.Scan(&owner, &n); err != nil {
				rows.Close()
				return nil, err
			}
			u := out[owner]
			c.set(&u, n)
			out[owner] = u
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}
