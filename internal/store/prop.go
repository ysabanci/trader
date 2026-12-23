package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"trader/internal/prop"
)

// propSchema stores the firm rule sets the user configures.
//
// Every rule is its own column rather than a JSON blob: these are the numbers
// an account lives or dies by, and a typo in a blob would be stored happily and
// discovered only when a report came out wrong.
const propSchema = `
CREATE TABLE IF NOT EXISTS prop_profiles (
  id                    INTEGER PRIMARY KEY AUTOINCREMENT,
  owner                 TEXT NOT NULL DEFAULT '',
  name                  TEXT NOT NULL,
  firm                  TEXT NOT NULL DEFAULT '',
  note                  TEXT NOT NULL DEFAULT '',
  initial_balance       REAL NOT NULL,
  currency              TEXT NOT NULL DEFAULT 'USD',
  profit_target_pct     REAL NOT NULL DEFAULT 0,
  daily_loss_pct        REAL NOT NULL DEFAULT 0,
  reset_hour            INTEGER NOT NULL DEFAULT 0,
  reset_minute          INTEGER NOT NULL DEFAULT 0,
  daily_of_day          INTEGER NOT NULL DEFAULT 0,
  daily_pauses          INTEGER NOT NULL DEFAULT 0,
  reset_zone            TEXT NOT NULL DEFAULT 'UTC',
  max_loss_pct          REAL NOT NULL DEFAULT 0,
  max_loss_mode         TEXT NOT NULL DEFAULT 'static',
  trail_stops_initial   INTEGER NOT NULL DEFAULT 0,
  min_trading_days      INTEGER NOT NULL DEFAULT 0,
  min_profitable_days   INTEGER NOT NULL DEFAULT 0,
  profitable_day_pct    REAL NOT NULL DEFAULT 0,
  best_day_share_pct    REAL NOT NULL DEFAULT 0,
  created               INTEGER NOT NULL,
  updated               INTEGER NOT NULL,
  UNIQUE (owner, name)
);
`

const propColumns = `id, name, firm, note, initial_balance, currency,
	profit_target_pct, daily_loss_pct, reset_hour, reset_zone, reset_minute, daily_of_day, daily_pauses,
	max_loss_pct, max_loss_mode, trail_stops_initial,
	min_trading_days, min_profitable_days, profitable_day_pct, best_day_share_pct`

// ErrProfileNameTaken is returned when a name collides with an existing profile.
var ErrProfileNameTaken = errors.New("bu isimde bir profil zaten var")

// PropProfiles returns every stored profile, newest first.
func (s *Store) PropProfiles(owner string) ([]prop.Profile, error) {
	rows, err := s.db.Query(`SELECT `+propColumns+` FROM prop_profiles WHERE owner=? ORDER BY firm, name`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []prop.Profile{}
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PropProfile returns one profile by id.
func (s *Store) PropProfile(owner string, id int64) (prop.Profile, error) {
	row := s.db.QueryRow(`SELECT `+propColumns+` FROM prop_profiles WHERE owner = ? AND id = ?`, owner, id)
	p, err := scanProfile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return prop.Profile{}, fmt.Errorf("profil bulunamadı: %d", id)
	}
	return p, err
}

func scanProfile(sc scanner) (prop.Profile, error) {
	var p prop.Profile
	var trail, ofDay, pauses int
	var mode string
	err := sc.Scan(&p.ID, &p.Name, &p.Firm, &p.Note, &p.InitialBalance, &p.Currency,
		&p.ProfitTargetPct, &p.DailyLossPct, &p.ResetHour, &p.ResetZone, &p.ResetMinute, &ofDay, &pauses,
		&p.MaxLossPct, &mode, &trail,
		&p.MinTradingDays, &p.MinProfitableDays, &p.ProfitableDayPct, &p.BestDaySharePct)
	p.MaxLossMode = prop.DrawdownMode(mode)
	p.TrailStopsAtInitial, p.DailyOfDayStart, p.DailyPauses = trail != 0, ofDay != 0, pauses != 0
	return p, err
}

// SaveProp inserts a new profile or updates the one whose id it carries. It
// returns the stored profile so the caller sees the id the database assigned.
func (s *Store) SaveProp(owner string, p prop.Profile) (prop.Profile, error) {
	if err := p.Validate(); err != nil {
		return prop.Profile{}, err
	}
	if p.MaxLossMode == "" {
		p.MaxLossMode = prop.Static
	}
	if p.Currency == "" {
		p.Currency = "USD"
	}
	if p.ResetZone == "" {
		p.ResetZone = "UTC"
	}
	now := time.Now().UTC().UnixMilli()
	args := []any{
		p.Name, p.Firm, p.Note, p.InitialBalance, p.Currency,
		p.ProfitTargetPct, p.DailyLossPct, p.ResetHour, p.ResetZone, p.ResetMinute, boolInt(p.DailyOfDayStart), boolInt(p.DailyPauses),
		p.MaxLossPct, string(p.MaxLossMode), boolInt(p.TrailStopsAtInitial),
		p.MinTradingDays, p.MinProfitableDays, p.ProfitableDayPct, p.BestDaySharePct,
	}

	if p.ID == 0 {
		res, err := s.db.Exec(`INSERT INTO prop_profiles
			(name, firm, note, initial_balance, currency,
			 profit_target_pct, daily_loss_pct, reset_hour, reset_zone, reset_minute, daily_of_day, daily_pauses,
			 max_loss_pct, max_loss_mode, trail_stops_initial,
			 min_trading_days, min_profitable_days, profitable_day_pct, best_day_share_pct,
			 created, updated, owner)
			VALUES (?,?,?,?,?, ?,?,?,?,?,?,?, ?,?,?, ?,?,?,?, ?,?,?)`,
			append(args, now, now, owner)...)
		if err != nil {
			return prop.Profile{}, nameErr(err)
		}
		p.ID, err = res.LastInsertId()
		return p, err
	}

	res, err := s.db.Exec(`UPDATE prop_profiles SET
		name=?, firm=?, note=?, initial_balance=?, currency=?,
		profit_target_pct=?, daily_loss_pct=?, reset_hour=?, reset_zone=?, reset_minute=?, daily_of_day=?, daily_pauses=?,
		max_loss_pct=?, max_loss_mode=?, trail_stops_initial=?,
		min_trading_days=?, min_profitable_days=?, profitable_day_pct=?, best_day_share_pct=?,
		updated=? WHERE owner=? AND id=?`, append(args, now, owner, p.ID)...)
	if err != nil {
		return prop.Profile{}, nameErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return prop.Profile{}, fmt.Errorf("profil bulunamadı: %d", p.ID)
	}
	return p, nil
}

// DeleteProp removes a profile.
func (s *Store) DeleteProp(owner string, id int64) error {
	res, err := s.db.Exec(`DELETE FROM prop_profiles WHERE owner = ? AND id = ?`, owner, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("profil bulunamadı: %d", id)
	}
	return nil
}

// nameErr turns the driver's UNIQUE violation into something the panel can show
// next to the name field.
func nameErr(err error) error {
	if err != nil && strings.Contains(strings.ToUpper(err.Error()), "UNIQUE") {
		return ErrProfileNameTaken
	}
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
