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
  program               TEXT NOT NULL DEFAULT '',
  phase                 TEXT NOT NULL DEFAULT '',
  created               INTEGER NOT NULL,
  updated               INTEGER NOT NULL,
  UNIQUE (owner, name)
);
`

const propColumns = `id, name, firm, note, initial_balance, currency,
	profit_target_pct, daily_loss_pct, reset_hour, reset_zone, reset_minute, daily_of_day, daily_pauses,
	max_loss_pct, max_loss_mode, trail_stops_initial,
	min_trading_days, min_profitable_days, profitable_day_pct, best_day_share_pct, program, phase`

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
		&p.MinTradingDays, &p.MinProfitableDays, &p.ProfitableDayPct, &p.BestDaySharePct, &p.Program, &p.Phase)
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
		p.MinTradingDays, p.MinProfitableDays, p.ProfitableDayPct, p.BestDaySharePct, p.Program, p.Phase,
	}

	if p.ID == 0 {
		if err := s.room("prop_profiles", "", owner, "", 1, MaxProps, 0, 0, "prop profili"); err != nil {
			return prop.Profile{}, err
		}
		res, err := s.db.Exec(`INSERT INTO prop_profiles
			(name, firm, note, initial_balance, currency,
			 profit_target_pct, daily_loss_pct, reset_hour, reset_zone, reset_minute, daily_of_day, daily_pauses,
			 max_loss_pct, max_loss_mode, trail_stops_initial,
			 min_trading_days, min_profitable_days, profitable_day_pct, best_day_share_pct, program, phase,
			 created, updated, owner)
			VALUES (?,?,?,?,?, ?,?,?,?,?,?,?, ?,?,?, ?,?,?,?,?,?, ?,?,?)`,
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
		min_trading_days=?, min_profitable_days=?, profitable_day_pct=?, best_day_share_pct=?, program=?, phase=?,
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

/* ── the ready-made programmes ──────────────────────────────────────────── */

// propRulesSchema keeps how the firms' pages compare with the programmes the
// panel offers, and an administrator's corrections of those. Neither belongs
// to an account.
const propRulesSchema = `
CREATE TABLE IF NOT EXISTS prop_firms (
  firm      TEXT PRIMARY KEY,
  baseline  TEXT NOT NULL DEFAULT '',
  seen      TEXT NOT NULL DEFAULT '',
  confirmed INTEGER NOT NULL DEFAULT 0,
  checked   INTEGER NOT NULL DEFAULT 0,
  tried     INTEGER NOT NULL DEFAULT 0,
  failing   INTEGER NOT NULL DEFAULT 0,
  told      INTEGER NOT NULL DEFAULT 0,
  error     TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS prop_programs (
  firm    TEXT NOT NULL,
  program TEXT NOT NULL,
  data    TEXT NOT NULL,
  updated INTEGER NOT NULL,
  PRIMARY KEY (firm, program)
);
-- What the administrator found looking at one kind of what is known of a firm by hand.
-- seen is the value they looked at (prop.Fact): for another one it says nothing.
CREATE TABLE IF NOT EXISTS prop_marks (
  firm   TEXT NOT NULL,
  kind   TEXT NOT NULL,
  seen   TEXT NOT NULL,
  note   TEXT NOT NULL DEFAULT '',
  marked INTEGER NOT NULL,
  PRIMARY KEY (firm, kind)
);
`

// PropFirm is one firm's pages against its programmes. The digests are the
// propwatch package's, kept as it wrote them.
type PropFirm struct {
	Firm           string
	Baseline, Seen string
	Confirmed      time.Time // when the numbers were last held to the pages by hand
	Checked        time.Time // the last reading that succeeded
	Tried          time.Time // the last reading
	Failing        time.Time // since when readings have failed; zero: they do not
	Told           time.Time // when the administrator was told of the change that stands
	Err            string
}

// PropFirms returns every firm read so far, by name.
func (s *Store) PropFirms() (map[string]PropFirm, error) {
	rows, err := s.db.Query(`SELECT firm, baseline, seen, confirmed, checked, tried, failing, told, error FROM prop_firms`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]PropFirm{}
	for rows.Next() {
		var f PropFirm
		var confirmed, checked, tried, failing, told int64
		if err := rows.Scan(&f.Firm, &f.Baseline, &f.Seen, &confirmed, &checked, &tried, &failing, &told, &f.Err); err != nil {
			return nil, err
		}
		f.Confirmed, f.Checked, f.Tried, f.Failing, f.Told =
			milli(confirmed), milli(checked), milli(tried), milli(failing), milli(told)
		out[f.Firm] = f
	}
	return out, rows.Err()
}

// SavePropFirm stores one firm's reading whole.
func (s *Store) SavePropFirm(f PropFirm) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO prop_firms
		(firm, baseline, seen, confirmed, checked, tried, failing, told, error) VALUES (?,?,?,?,?,?,?,?,?)`,
		f.Firm, f.Baseline, f.Seen, unmilli(f.Confirmed), unmilli(f.Checked), unmilli(f.Tried), unmilli(f.Failing), unmilli(f.Told), f.Err)
	return err
}

// PropProgram is an administrator's correction of one programme.
type PropProgram struct {
	Firm, Program string
	Data          string // a prop.Preset
	Updated       time.Time
}

// PropPrograms returns the corrections.
func (s *Store) PropPrograms() ([]PropProgram, error) {
	rows, err := s.db.Query(`SELECT firm, program, data, updated FROM prop_programs ORDER BY firm, program`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PropProgram
	for rows.Next() {
		var p PropProgram
		var updated int64
		if err := rows.Scan(&p.Firm, &p.Program, &p.Data, &updated); err != nil {
			return nil, err
		}
		p.Updated = milli(updated)
		out = append(out, p)
	}
	return out, rows.Err()
}

// SavePropProgram stores a correction in place of an earlier one.
func (s *Store) SavePropProgram(p PropProgram) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO prop_programs (firm, program, data, updated) VALUES (?,?,?,?)`,
		p.Firm, p.Program, p.Data, unmilli(p.Updated))
	return err
}

// DeletePropProgram takes a correction back.
func (s *Store) DeletePropProgram(firm, program string) error {
	_, err := s.db.Exec(`DELETE FROM prop_programs WHERE firm=? AND program=?`, firm, program)
	return err
}

// PropMark is what the administrator found looking at one thing known of a firm by hand:
// that it is right, or Note, which says what is right instead.
type PropMark struct {
	Firm, Kind, Seen string
	Note             string
	Marked           time.Time
}

// PropMarks returns the marks made so far.
func (s *Store) PropMarks() ([]PropMark, error) {
	rows, err := s.db.Query(`SELECT firm, kind, seen, note, marked FROM prop_marks ORDER BY firm, kind`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PropMark
	for rows.Next() {
		var m PropMark
		var marked int64
		if err := rows.Scan(&m.Firm, &m.Kind, &m.Seen, &m.Note, &marked); err != nil {
			return nil, err
		}
		m.Marked = milli(marked)
		out = append(out, m)
	}
	return out, rows.Err()
}

// SavePropMark stores a mark in place of an earlier one.
func (s *Store) SavePropMark(m PropMark) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO prop_marks (firm, kind, seen, note, marked) VALUES (?,?,?,?,?)`,
		m.Firm, m.Kind, m.Seen, m.Note, unmilli(m.Marked))
	return err
}

// DeletePropMark takes a mark back.
func (s *Store) DeletePropMark(firm, kind string) error {
	_, err := s.db.Exec(`DELETE FROM prop_marks WHERE firm=? AND kind=?`, firm, kind)
	return err
}

// milli and unmilli keep the zero time as 0, where UnixMilli would write the
// year 1.
func milli(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

func unmilli(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}
