package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"trader/internal/prop"
)

// An account can run several demos side by side, as people hold evaluations
// at more than one firm. Each is a row of its own that outlives its end: a
// demo that reached its target or its loss limit takes no more trades, but
// what it did is what the statistics are made of.
//
// demo_accounts is what stood here before, one account each; the migration
// "demos" reads it once and nothing does after that.
const demosSchema = `
CREATE TABLE IF NOT EXISTS demos (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  owner          TEXT NOT NULL,
  name           TEXT NOT NULL DEFAULT 'Demo',
  currency       TEXT NOT NULL DEFAULT 'USD',
  start_balance  REAL NOT NULL,
  balance        REAL NOT NULL,
  created        INTEGER NOT NULL,
  picked         INTEGER NOT NULL DEFAULT 0,
  fees           TEXT NOT NULL DEFAULT '',
  rules          TEXT NOT NULL DEFAULT '',
  day_higher     INTEGER NOT NULL DEFAULT 0,
  price          REAL NOT NULL DEFAULT 0,
  price_currency TEXT NOT NULL DEFAULT '',
  price_monthly  INTEGER NOT NULL DEFAULT 0,
  state          TEXT NOT NULL DEFAULT 'open',
  reason         TEXT NOT NULL DEFAULT '',
  ended          INTEGER NOT NULL DEFAULT 0,
  day_key        TEXT NOT NULL DEFAULT '',
  day_start      REAL NOT NULL DEFAULT 0,
  peak           REAL NOT NULL DEFAULT 0,
  paused         TEXT NOT NULL DEFAULT '',
  worst_day      REAL NOT NULL DEFAULT 0,
  worst_max      REAL NOT NULL DEFAULT 0,
  swap_free      INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS demos_owner ON demos (owner, picked);
`

// The states of a demo. Open takes trades; the others do not.
const (
	DemoRunning = "open"
	DemoPassed  = "passed"
	DemoFailed  = "failed"
	DemoLeft    = "left" // given up for a new one, its rules neither met nor broken
)

// Why a demo failed.
const (
	DemoDailyLoss = "daily"
	DemoMaxLoss   = "max"
)

// MaxDemos bounds the demos one account can have open at once.
const MaxDemos = 10

// DemoAccount is one demo: play money, and the firm's rules it is held to.
type DemoAccount struct {
	ID       int64     `json:"id"`
	Owner    string    `json:"-"`
	Name     string    `json:"name"`
	Currency string    `json:"currency"`
	Start    float64   `json:"start"`
	Balance  float64   `json:"balance"`
	Created  time.Time `json:"created"`
	Picked   time.Time `json:"picked"` // when its owner last turned to it
	// Fees says whose commission its trades pay: "" the firm whose rules it
	// runs under, or of the prop account being tracked for a free demo;
	// DemoNoFees nobody's, else a programme's as "firm|program".
	Fees string `json:"fees"`
	// SwapFree says it is held on the account without swap that some firms sell;
	// of a firm that sells none it says nothing.
	SwapFree bool `json:"swapFree,omitempty"`
	// Rules are the firm's as they were when it began, nil for a free demo,
	// which is held to nothing and never ends by itself. DayHigher says the
	// firm measures the day from the better of the balance and the equity it
	// opened with.
	Rules     *prop.Profile `json:"rules,omitempty"`
	DayHigher bool          `json:"-"`
	// Price is what the firm asks for this evaluation, 0 where it is not known.
	// PriceMonthly is a price paid again every month until it is passed.
	Price         float64    `json:"price,omitempty"`
	PriceCurrency string     `json:"priceCurrency,omitempty"`
	PriceMonthly  bool       `json:"priceMonthly,omitempty"`
	State         string     `json:"state"`
	Reason        string     `json:"reason,omitempty"`
	Ended         *time.Time `json:"ended,omitempty"`

	// DayKey and DayStart are the firm's day and what it opened with, Peak
	// what a trailing floor hangs from (prop.Account's); Paused is the day a
	// firm that only stops the day has stopped.
	DayKey   string  `json:"-"`
	DayStart float64 `json:"-"`
	Peak     float64 `json:"-"`
	Paused   string  `json:"-"`
	// WorstDay and WorstMax are the most of the daily and the total limit it
	// ever had used up, 1 being all of it.
	WorstDay float64 `json:"worstDay,omitempty"`
	WorstMax float64 `json:"worstMax,omitempty"`
}

const demoColumns = `id, owner, name, currency, start_balance, balance, created, picked, fees, rules, day_higher, price, price_currency, price_monthly,
	state, reason, ended, day_key, day_start, peak, paused, worst_day, worst_max, swap_free`

func scanDemo(sc scanner) (DemoAccount, error) {
	var a DemoAccount
	var created, picked, ended int64
	var rules string
	err := sc.Scan(&a.ID, &a.Owner, &a.Name, &a.Currency, &a.Start, &a.Balance, &created, &picked, &a.Fees, &rules, &a.DayHigher, &a.Price, &a.PriceCurrency, &a.PriceMonthly,
		&a.State, &a.Reason, &ended, &a.DayKey, &a.DayStart, &a.Peak, &a.Paused, &a.WorstDay, &a.WorstMax, &a.SwapFree)
	if err != nil {
		return a, err
	}
	a.Created, a.Picked = time.UnixMilli(created).UTC(), time.UnixMilli(picked).UTC()
	if ended > 0 {
		t := time.UnixMilli(ended).UTC()
		a.Ended = &t
	}
	if rules != "" {
		a.Rules = new(prop.Profile)
		if err := json.Unmarshal([]byte(rules), a.Rules); err != nil {
			return a, fmt.Errorf("demo %d kuralları okunamadı: %w", a.ID, err)
		}
	}
	return a, nil
}

// querier is the database or a transaction on it.
type querier interface {
	Query(string, ...any) (*sql.Rows, error)
}

func queryDemos(q querier, where string, args ...any) ([]DemoAccount, error) {
	rows, err := q.Query(`SELECT `+demoColumns+` FROM demos WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DemoAccount{}
	for rows.Next() {
		a, err := scanDemo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func oneDemo(list []DemoAccount, err error) (DemoAccount, error) {
	if err != nil {
		return DemoAccount{}, err
	}
	if len(list) == 0 {
		return DemoAccount{}, ErrNoDemo
	}
	return list[0], nil
}

// DemoAccountOf returns the demo owner is looking at — the one picked last —
// and ErrNoDemo if there is none.
func (s *Store) DemoAccountOf(owner string) (DemoAccount, error) {
	return oneDemo(queryDemos(s.db, `owner=? ORDER BY picked DESC, id DESC LIMIT 1`, owner))
}

// Demo returns one of owner's demos.
func (s *Store) Demo(owner string, id int64) (DemoAccount, error) {
	return oneDemo(queryDemos(s.db, `owner=? AND id=?`, owner, id))
}

// Demos returns owner's demos, the newest first.
func (s *Store) Demos(owner string) ([]DemoAccount, error) {
	return queryDemos(s.db, `owner=? ORDER BY id DESC`, owner)
}

// RuledDemos returns every account's running demos that are held to rules.
func (s *Store) RuledDemos() ([]DemoAccount, error) {
	return queryDemos(s.db, `state=? AND rules<>'' ORDER BY id`, DemoRunning)
}

// StartDemo opens a demo with a's name, balance, fees and rules, and puts it
// before its owner. A name already used gets a number: the Journal files the
// trades under it.
func (s *Store) StartDemo(a DemoAccount, now time.Time) (DemoAccount, error) {
	if !(a.Start > 0) || a.Start > 1e9 {
		return a, errors.New("bakiye 0 ile 1 milyar arasında olmalı")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return a, err
	}
	defer tx.Rollback()
	if a, err = startDemo(tx, a, now); err != nil {
		return a, err
	}
	return a, tx.Commit()
}

func startDemo(tx *sql.Tx, a DemoAccount, now time.Time) (DemoAccount, error) {
	var running int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM demos WHERE owner=? AND state=?`, a.Owner, DemoRunning).Scan(&running); err != nil {
		return a, err
	}
	if running >= MaxDemos {
		return a, fmt.Errorf("aynı anda en fazla %d demo açık olabilir; birini bırak", MaxDemos)
	}
	rules := ""
	if a.Rules != nil {
		if err := a.Rules.Validate(); err != nil {
			return a, err
		}
		b, err := json.Marshal(a.Rules)
		if err != nil {
			return a, err
		}
		rules = string(b)
	} else if a.Name == "" {
		a.Name = DemoName
	}
	// The Journal tells one demo's trades from another's by its name.
	var err error
	if a.Name, err = freeName(tx, a.Owner, a.Name); err != nil {
		return a, err
	}
	if a.Currency == "" {
		a.Currency = "USD"
	}
	a.Balance, a.State, a.Reason, a.Ended, a.Peak = a.Start, DemoRunning, "", nil, a.Start
	a.DayKey, a.DayStart, a.Paused, a.WorstDay, a.WorstMax = "", a.Start, "", 0, 0
	a.Created = now.UTC()
	res, err := tx.Exec(`INSERT INTO demos (owner, name, currency, start_balance, balance, created, picked, fees, rules, day_higher, price, price_currency, price_monthly, day_start, peak, swap_free)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, a.Owner, a.Name, a.Currency, a.Start, a.Balance, now.UnixMilli(), now.UnixMilli(), a.Fees, rules, a.DayHigher,
		a.Price, a.PriceCurrency, a.PriceMonthly, a.DayStart, a.Peak, a.SwapFree)
	if err != nil {
		return a, err
	}
	a.ID, err = res.LastInsertId()
	return a, err
}

// DemoName is the first free demo's name, and the account its trades are filed
// under in the Journal. One started over is "Demo #2".
const DemoName = "Demo"

// freeName is name, or name with the number after the last that one of owner's demos
// has, or an account they keep in the Journal by hand. The numbers of deleted ones
// are not handed out again while a later one is there: it would look older than it is.
func freeName(tx *sql.Tx, owner, name string) (string, error) {
	rows, err := tx.Query(`SELECT name FROM demos WHERE owner=?1
		UNION SELECT account FROM journal_trades WHERE owner=?1 AND source<>?2 AND book=''`, owner, SourceDemo)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	last := 0
	for rows.Next() {
		var taken string
		if err := rows.Scan(&taken); err != nil {
			return "", err
		}
		if taken == name {
			last = max(last, 1)
		} else if no, ok := strings.CutPrefix(taken, name+" #"); ok {
			if n, err := strconv.Atoi(no); err == nil {
				last = max(last, n)
			}
		}
	}
	if last > 0 {
		name = fmt.Sprintf("%s #%d", name, last+1)
	}
	return name, rows.Err()
}

// handAccount is the account a trade written down by hand is filed under: the name
// it was given, or with " (Journal)" after it where that is one of owner's demos. A
// demo's own trades alone make its balance.
func handAccount(q querier, owner, name string) (string, error) {
	rows, err := q.Query(`SELECT 1 FROM demos WHERE owner=? AND name=? LIMIT 1`, owner, name)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if rows.Next() {
		name += " (Journal)"
	}
	return name, rows.Err()
}

// PickDemo puts one of owner's demos before them.
func (s *Store) PickDemo(owner string, id int64, now time.Time) error {
	return changedOne(s.db.Exec(`UPDATE demos SET picked=? WHERE owner=? AND id=?`, now.UnixMilli(), owner, id))
}

// SetDemoFees says whose commission one of owner's demos pays from now on.
func (s *Store) SetDemoFees(owner string, id int64, fees string) error {
	return changedOne(s.db.Exec(`UPDATE demos SET fees=? WHERE owner=? AND id=?`, fees, owner, id))
}

// SetDemoSwapFree puts one of owner's demos on its firm's account without swap, or
// takes it off.
func (s *Store) SetDemoSwapFree(owner string, id int64, free bool) error {
	return changedOne(s.db.Exec(`UPDATE demos SET swap_free=? WHERE owner=? AND id=?`, free, owner, id))
}

func changedOne(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoDemo
	}
	return nil
}

// EndDemo closes a demo to trading: passed, failed or left. Its pending orders
// are cancelled with it. It refuses while a position is open, which nothing
// would look after any more. One left before its first trade has nothing to
// keep and goes altogether.
func (s *Store) EndDemo(id int64, state, reason string, now time.Time) (DemoAccount, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return DemoAccount{}, err
	}
	defer tx.Rollback()
	a, err := oneDemo(queryDemos(tx, `id=?`, id))
	if err != nil {
		return a, err
	}
	if err := endDemo(tx, id, state, reason, now); err != nil {
		return a, err
	}
	at := now.UTC()
	a.State, a.Reason, a.Ended = state, reason, &at
	return a, tx.Commit()
}

func endDemo(tx *sql.Tx, id int64, state, reason string, now time.Time) error {
	var trades, open int
	if err := tx.QueryRow(`SELECT COUNT(*), COALESCE(SUM(outcome=?), 0) FROM demo_positions WHERE demo_id=?`, DemoOpen, id).Scan(&trades, &open); err != nil {
		return err
	}
	if open > 0 {
		return errors.New("önce açık pozisyonları kapat")
	}
	if trades == 0 && state == DemoLeft {
		if _, err := tx.Exec(`DELETE FROM demo_orders WHERE demo_id=?`, id); err != nil {
			return err
		}
		return changedOne(tx.Exec(`DELETE FROM demos WHERE id=? AND state=?`, id, DemoRunning))
	}
	if _, err := tx.Exec(`UPDATE demo_orders SET status=?, done=? WHERE demo_id=? AND status=?`, DemoCancelled, now.UnixMilli(), id, DemoPending); err != nil {
		return err
	}
	return changedOne(tx.Exec(`UPDATE demos SET state=?, reason=?, ended=? WHERE id=? AND state=?`, state, reason, now.UnixMilli(), id, DemoRunning))
}

// DropDemo deletes one of owner's demos that has ended, and its trades with it, in the
// Journal too: nothing counts it any more.
func (s *Store) DropDemo(owner string, id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	a, err := oneDemo(queryDemos(tx, `owner=? AND id=?`, owner, id))
	if err != nil {
		return err
	}
	if a.State == DemoRunning {
		return errors.New("süren deneme silinmez; önce bırak")
	}
	for _, stmt := range []string{
		`DELETE FROM journal_trades WHERE owner=?1 AND source='demo' AND id IN (SELECT journal_id FROM demo_positions WHERE demo_id=?2)`,
		`DELETE FROM demo_positions WHERE owner=?1 AND demo_id=?2`,
		`DELETE FROM demo_orders WHERE owner=?1 AND demo_id=?2`,
		`DELETE FROM demos WHERE owner=?1 AND id=?2`,
	} {
		if _, err := tx.Exec(stmt, owner, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DemoPart is one of the demos a free one is divided into: how it is to stand,
// and the positions that are its.
type DemoPart struct {
	Account   DemoAccount
	Positions []int64
}

// DivideDemo has parts take the place of a free demo, in order: the first keeps
// its row, the others are new, and the last is put before its owner. The
// positions go with their part, in the Journal too, and the pending orders to
// the last, unless that has ended.
func (s *Store) DivideDemo(free DemoAccount, parts []DemoPart, now time.Time) ([]DemoAccount, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	was, err := freeDemo(tx, free.Owner)
	if err != nil {
		return nil, err
	}
	var held int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM demo_positions WHERE demo_id=?`, free.ID).Scan(&held); err != nil {
		return nil, err
	}
	for _, p := range parts {
		held -= len(p.Positions)
	}
	if was.ID != free.ID || held != 0 || len(parts) == 0 {
		return nil, errors.New("serbest demo bu sırada değişti; yeniden dene")
	}
	out := make([]DemoAccount, len(parts))
	for i, part := range parts {
		a := part.Account
		a.Owner = free.Owner
		if a.Name, err = freeName(tx, a.Owner, a.Name); err != nil {
			return nil, err
		}
		if i == 0 {
			a.ID, a.Created = free.ID, free.Created
		} else {
			res, err := tx.Exec(`INSERT INTO demos (owner, start_balance, balance, created) VALUES (?,?,?,?)`, a.Owner, a.Start, a.Balance, a.Created.UnixMilli())
			if err != nil {
				return nil, err
			}
			if a.ID, err = res.LastInsertId(); err != nil {
				return nil, err
			}
		}
		rules, err := json.Marshal(a.Rules)
		if err != nil {
			return nil, err
		}
		var ended int64
		if a.Ended != nil {
			ended = a.Ended.UnixMilli()
		}
		if _, err := tx.Exec(`UPDATE demos SET name=?, currency=?, balance=?, picked=?, fees='', rules=?, day_higher=?, price=?, price_currency=?, price_monthly=?,
			state=?, reason=?, ended=?, day_key=?, day_start=?, peak=?, worst_day=?, worst_max=? WHERE id=?`,
			a.Name, a.Currency, a.Balance, now.UnixMilli()+int64(i), string(rules), a.DayHigher, a.Price, a.PriceCurrency, a.PriceMonthly,
			a.State, a.Reason, ended, a.DayKey, a.DayStart, a.Peak, a.WorstDay, a.WorstMax, a.ID); err != nil {
			return nil, err
		}
		for _, id := range part.Positions {
			if err := changedOne(tx.Exec(`UPDATE demo_positions SET demo_id=? WHERE id=? AND owner=? AND demo_id=?`, a.ID, id, a.Owner, free.ID)); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(`UPDATE journal_trades SET account=? WHERE owner=? AND source=? AND id=(SELECT journal_id FROM demo_positions WHERE id=?)`,
				a.Name, a.Owner, SourceDemo, id); err != nil {
				return nil, err
			}
		}
		out[i] = a
	}
	last := out[len(out)-1]
	move, args := `UPDATE demo_orders SET demo_id=? WHERE demo_id=? AND status=?`, []any{last.ID, free.ID, DemoPending}
	if last.State != DemoRunning {
		move, args = `UPDATE demo_orders SET status=?, done=? WHERE demo_id=? AND status=?`, []any{DemoCancelled, now.UnixMilli(), free.ID, DemoPending}
	}
	if _, err := tx.Exec(move, args...); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

// SaveDemoDay writes where a demo's day, its peak and its worst moments stand.
// The worst ones only ever grow, so that a write overtaken by a later one takes
// nothing back.
func (s *Store) SaveDemoDay(a DemoAccount) error {
	_, err := s.db.Exec(`UPDATE demos SET day_key=?, day_start=?, peak=?, paused=?, worst_day=MAX(worst_day, ?), worst_max=MAX(worst_max, ?) WHERE id=?`,
		a.DayKey, a.DayStart, a.Peak, a.Paused, a.WorstDay, a.WorstMax, a.ID)
	return err
}

// FreeDemo returns owner's running free demo, ErrNoDemo if there is none.
func (s *Store) FreeDemo(owner string) (DemoAccount, error) { return freeDemo(s.db, owner) }

func freeDemo(q querier, owner string) (DemoAccount, error) {
	return oneDemo(queryDemos(q, `owner=? AND state=? AND rules='' ORDER BY picked DESC, id DESC LIMIT 1`, owner, DemoRunning))
}

// ResetDemo starts owner's free demo over at balance and puts it before them.
// There is one at a time: the one that was running is left, what it did kept,
// and it refuses while a position is open there. The evaluations go on.
func (s *Store) ResetDemo(owner string, balance float64, now time.Time) (DemoAccount, error) {
	if !(balance > 0) || balance > 1e9 {
		return DemoAccount{}, errors.New("bakiye 0 ile 1 milyar arasında olmalı")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return DemoAccount{}, err
	}
	defer tx.Rollback()
	next := DemoAccount{Owner: owner, Start: balance}
	was, err := freeDemo(tx, owner)
	switch {
	case errors.Is(err, ErrNoDemo):
	case err != nil:
		return DemoAccount{}, err
	default:
		next.Fees, next.SwapFree = was.Fees, was.SwapFree
		if err := endDemo(tx, was.ID, DemoLeft, "", now); err != nil {
			return DemoAccount{}, err
		}
	}
	if next, err = startDemo(tx, next, now); err != nil {
		return DemoAccount{}, err
	}
	return next, tx.Commit()
}

// DemoTradeCounts is how many positions, open or closed, each of owner's demos
// has had.
func (s *Store) DemoTradeCounts(owner string) (map[int64]int, error) {
	rows, err := s.db.Query(`SELECT demo_id, COUNT(*) FROM demo_positions WHERE owner=? GROUP BY demo_id`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// DemoTrades returns every closed position of owner's demos, oldest first:
// what the statistics are made of.
func (s *Store) DemoTrades(owner string) ([]DemoPosition, error) {
	return queryDemoPositions(s.db, `owner=? AND outcome<>? ORDER BY exit_ts, id`, owner, DemoOpen)
}

// DemoTradesOf returns the closed positions of one demo, oldest first.
func (s *Store) DemoTradesOf(id int64) ([]DemoPosition, error) {
	return queryDemoPositions(s.db, `demo_id=? AND outcome<>? ORDER BY exit_ts, id`, id, DemoOpen)
}
