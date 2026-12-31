package store

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"trader/internal/instrument"
	"trader/internal/prop"
)

// demoSchema holds what the demos (demos.go) trade: play money at live prices.
// A demo's balance moves only when a position closes, by what it made; the
// open positions float on top of it and are priced by whoever reads them.
//
// A position opened here is also written to the journal (source "demo"), and
// kept in step with it as it closes, so the journal's statistics cover demo
// trades without being told about them. The prop panel leaves them out: it
// follows a real account.
const demoSchema = `
CREATE TABLE IF NOT EXISTS demo_accounts (
  owner         TEXT PRIMARY KEY,
  currency      TEXT NOT NULL DEFAULT 'USD',
  start_balance REAL NOT NULL,
  balance       REAL NOT NULL,
  created       INTEGER NOT NULL,
  fees          TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS demo_orders (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  owner       TEXT NOT NULL,
  symbol      TEXT NOT NULL,
  side        TEXT NOT NULL,
  type        TEXT NOT NULL,
  lots        REAL NOT NULL,
  price       REAL NOT NULL,
  stop        REAL NOT NULL DEFAULT 0,
  target      REAL NOT NULL DEFAULT 0,
  status      TEXT NOT NULL DEFAULT 'pending',
  created     INTEGER NOT NULL,
  done        INTEGER NOT NULL DEFAULT 0,
  position_id INTEGER NOT NULL DEFAULT 0,
  changed     INTEGER NOT NULL DEFAULT 0,
  demo_id     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS demo_orders_owner ON demo_orders (owner, status);
CREATE TABLE IF NOT EXISTS demo_positions (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  owner      TEXT NOT NULL,
  symbol     TEXT NOT NULL,
  side       TEXT NOT NULL,
  lots       REAL NOT NULL,
  entry      REAL NOT NULL,
  entry_ts   INTEGER NOT NULL,
  stop       REAL NOT NULL DEFAULT 0,
  target     REAL NOT NULL DEFAULT 0,
  exit       REAL NOT NULL DEFAULT 0,
  exit_ts    INTEGER NOT NULL DEFAULT 0,
  outcome    TEXT NOT NULL DEFAULT 'open',
  pnl        REAL NOT NULL DEFAULT 0,
  contract   REAL NOT NULL DEFAULT 1,
  rate       REAL NOT NULL DEFAULT 1,
  journal_id INTEGER NOT NULL DEFAULT 0,
  mae        REAL NOT NULL DEFAULT 0,
  mfe        REAL NOT NULL DEFAULT 0,
  closed_lots REAL NOT NULL DEFAULT 0,
  closed_sum REAL NOT NULL DEFAULT 0,
  realized   REAL NOT NULL DEFAULT 0,
  fee        REAL NOT NULL DEFAULT 0,
  changed    INTEGER NOT NULL DEFAULT 0,
  demo_id    INTEGER NOT NULL DEFAULT 0,
  first_stop REAL NOT NULL DEFAULT 0,
  trail      REAL NOT NULL DEFAULT 0,
  even_at    REAL NOT NULL DEFAULT 0,
  swap       REAL NOT NULL DEFAULT 0,
  swapped    REAL NOT NULL DEFAULT 0,
  parted     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS demo_positions_owner ON demo_positions (owner, outcome);
`

// Demo order types and states, and the ways a position ends.
const (
	DemoLimit = "limit"
	DemoStop  = "stop"

	DemoPending   = "pending"
	DemoFilled    = "filled"
	DemoCancelled = "cancelled"

	DemoOpen   = "open"
	DemoHitSL  = "stop"
	DemoHitTP  = "target"
	DemoClosed = "manual"
)

// SourceDemo marks a journal trade the demo account wrote.
const SourceDemo = "demo"

// MaxDemoOrders bounds the pending orders and open positions one account can
// make the engine watch.
const MaxDemoOrders = 100

// ErrNoDemo is returned for an account that has no demo account yet.
var ErrNoDemo = errors.New("demo hesap yok")

// ErrDemoGone is returned when an order or position is no longer there to act
// on: filled, cancelled or closed in the meantime.
var ErrDemoGone = errors.New("emir ya da pozisyon artık açık değil")

// DemoNoFees is the DemoAccount.Fees of an account that trades free of
// commission.
const DemoNoFees = "none"

// DemoOrder is a pending limit or stop order.
type DemoOrder struct {
	ID         int64      `json:"id"`
	Owner      string     `json:"-"`
	DemoID     int64      `json:"demo"`
	Symbol     string     `json:"symbol"`
	Side       string     `json:"side"` // long or short
	Type       string     `json:"type"` // limit or stop
	Lots       float64    `json:"lots"`
	Price      float64    `json:"price"`
	Stop       float64    `json:"stop"`
	Target     float64    `json:"target"`
	Status     string     `json:"status"`
	Created    time.Time  `json:"created"`
	Done       *time.Time `json:"done,omitempty"`
	PositionID int64      `json:"positionId,omitempty"`
	// Changed is when it was placed or last moved: a candle that began before
	// says nothing about it.
	Changed time.Time `json:"-"`
}

// DemoPosition is a position, open or closed. Contract and Rate are fixed at
// the fill: units per lot, and account currency per unit of the quote
// currency. Fee is fixed there too: what one lot pays the firm to be opened
// and closed, and Swap: what a night takes from one lot, below 0, or gives it.
// So P&L = (move × contract × rate − fee + swap × nights) × lots.
//
// MAE and MFE are the worst and the best price it could have closed at while
// open (the bid for a long, the ask for a short). A part closed early is
// booked at once: Lots is what is still open, ClosedLots what went before at
// ClosedSum ÷ ClosedLots on average, Realized what that made. Once the whole
// position is closed Lots is all of it again and Exit the average exit.
type DemoPosition struct {
	ID         int64      `json:"id"`
	Owner      string     `json:"-"`
	DemoID     int64      `json:"demo"`
	Symbol     string     `json:"symbol"`
	Side       string     `json:"side"`
	Lots       float64    `json:"lots"`
	Entry      float64    `json:"entry"`
	EntryTime  time.Time  `json:"entryTime"`
	Stop       float64    `json:"stop"`
	Target     float64    `json:"target"`
	Exit       float64    `json:"exit,omitempty"`
	ExitTime   *time.Time `json:"exitTime,omitempty"`
	Outcome    string     `json:"outcome"`
	PnL        float64    `json:"pnl"`
	Contract   float64    `json:"contract"`
	Rate       float64    `json:"rate"`
	Fee        float64    `json:"fee,omitempty"`
	Swap       float64    `json:"swap,omitempty"`
	JournalID  int64      `json:"journalId,omitempty"`
	MAE        float64    `json:"mae,omitempty"`
	MFE        float64    `json:"mfe,omitempty"`
	ClosedLots float64    `json:"closedLots,omitempty"`
	ClosedSum  float64    `json:"-"`
	Realized   float64    `json:"realized,omitempty"`
	// Parted is when the last part of it was closed early, which stands for all of
	// Realized while the rest is open.
	Parted time.Time `json:"-"`
	// Swapped is what the nights have made on the lots closed so far: on all of
	// them once the position is closed.
	Swapped float64 `json:"swapped,omitempty"`
	// Booked is what the close that returned it put on the balance.
	Booked float64 `json:"-"`
	// Changed is when it was opened or its stop and target last moved, as
	// DemoOrder's.
	Changed time.Time `json:"-"`
	// FirstStop is the first stop it was given, at the open or later: what was
	// put at risk, wherever the stop has been moved since.
	FirstStop float64 `json:"-"`
	// Trail is the distance the stop keeps behind the best price the position
	// could close at, 0 for a stop that stays where it was put. EvenAt is the
	// price at which it goes, once, to where the position loses nothing.
	Trail  float64 `json:"trail,omitempty"`
	EvenAt float64 `json:"evenAt,omitempty"`
}

// Risk is what the position stood to lose at its first stop, in the account's
// currency, and false for one that had none, or got it only once it was ahead.
func (p DemoPosition) Risk() (float64, bool) {
	move := p.Entry - p.FirstStop
	if p.Side == "short" {
		move = -move
	}
	if !(p.FirstStop > 0) || move <= 0 {
		return 0, false
	}
	return move * p.Lots * p.Contract * p.Rate, true
}

// Nights is how many nights the position has been charged for by at; none are
// counted for one that pays nothing.
func (p DemoPosition) Nights(at time.Time) int {
	if p.Swap == 0 {
		return 0
	}
	return prop.Nights(instrument.Infer(p.Symbol).Class, p.EntryTime, at)
}

// PnLAt is what the position makes if it closes at price at that moment, in the
// account's currency, with the commission for both ways and the nights it has
// been held over taken in.
func (p DemoPosition) PnLAt(price float64, at time.Time) float64 {
	move := price - p.Entry
	if p.Side == "short" {
		move = -move
	}
	return (move*p.Contract*p.Rate - p.LotCost(at)) * p.Lots
}

// Stretch widens the position's MAE and MFE to take in price, a price it
// could close at, and says whether either moved.
func (p *DemoPosition) Stretch(price float64) bool {
	if !(price > 0) {
		return false
	}
	worse, better := math.Min, math.Max
	if p.Side == "short" {
		worse, better = math.Max, math.Min
	}
	mae, mfe := price, price
	if p.MAE > 0 {
		mae = worse(p.MAE, price)
	}
	if p.MFE > 0 {
		mfe = better(p.MFE, price)
	}
	moved := mae != p.MAE || mfe != p.MFE
	p.MAE, p.MFE = mae, mfe
	return moved
}

// side is 1 for a long and −1 for a short: a price ahead of another by it is the
// better one to close at, and the tighter one for a stop.
func (p DemoPosition) side() float64 {
	if p.Side == "short" {
		return -1
	}
	return 1
}

// Ahead is how far price is ahead of level for the position, below 0 past it.
func (p DemoPosition) Ahead(price, level float64) float64 { return p.side() * (price - level) }

// LotCost is what one lot has paid by at: the commission, and the nights it was
// held over, which a swap above 0 gives back from.
func (p DemoPosition) LotCost(at time.Time) float64 { return p.Fee - p.Swap*float64(p.Nights(at)) }

// EvenPrice is where the position makes nothing at that moment: its entry, or past
// it by what the commission and the nights take.
func (p DemoPosition) EvenPrice(at time.Time) float64 {
	return Tidy(p.Entry + p.side()*p.LotCost(at)/(p.Contract*p.Rate))
}

// OneR is where the position is ahead by what its first stop risked, false for
// one that had no stop on the losing side.
func (p DemoPosition) OneR() (float64, bool) {
	risk := p.Ahead(p.Entry, p.FirstStop)
	if !(p.FirstStop > 0) || !(risk > 0) {
		return 0, false
	}
	return Tidy(p.Entry + p.side()*risk), true
}

// Follow moves the stop after price, one the position could close at then, and
// says whether anything about it changed. One that trails keeps its distance; one
// that waits for EvenAt goes to where the position loses nothing and has then done
// its work. A stop is only ever tightened, and never put at or past the price.
func (p *DemoPosition) Follow(price float64, at time.Time) bool {
	if !(price > 0) || !(p.Stop > 0) {
		return false
	}
	was, done := p.Stop, false
	tighten := func(to float64) {
		if p.Ahead(to, p.Stop) > 0 && p.Ahead(price, to) > 0 {
			p.Stop = to
		}
	}
	if p.Trail > 0 {
		tighten(Tidy(price - p.side()*p.Trail))
	}
	if p.EvenAt > 0 && p.Ahead(price, p.EvenAt) >= 0 && p.Ahead(price, p.EvenPrice(at)) > 0 {
		tighten(p.EvenPrice(at))
		p.EvenAt, done = 0, true
	}
	return done || p.Stop != was
}

// Tidy drops the noise a sum of prices leaves in its last digits, as the pages do
// (toPrecision(10)): a level is compared and shown as it was meant.
func Tidy(v float64) float64 {
	out, err := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 10, 64), 64)
	if err != nil {
		return v
	}
	return out
}

const demoOrderColumns = `id, owner, symbol, side, type, lots, price, stop, target, status, created, done, position_id, changed, demo_id`

func scanDemoOrder(sc scanner) (DemoOrder, error) {
	var o DemoOrder
	var created, done, changed int64
	err := sc.Scan(&o.ID, &o.Owner, &o.Symbol, &o.Side, &o.Type, &o.Lots, &o.Price, &o.Stop, &o.Target,
		&o.Status, &created, &done, &o.PositionID, &changed, &o.DemoID)
	o.Created = time.UnixMilli(created).UTC()
	o.Changed = time.UnixMilli(max(created, changed)).UTC()
	if done > 0 {
		t := time.UnixMilli(done).UTC()
		o.Done = &t
	}
	return o, err
}

const demoPositionColumns = `id, owner, symbol, side, lots, entry, entry_ts, stop, target, exit, exit_ts,
	outcome, pnl, contract, rate, journal_id, mae, mfe, closed_lots, closed_sum, realized, fee, changed, demo_id, first_stop, trail, even_at, swap, swapped, parted`

func scanDemoPosition(sc scanner) (DemoPosition, error) {
	var p DemoPosition
	var entry, exit, changed, parted int64
	err := sc.Scan(&p.ID, &p.Owner, &p.Symbol, &p.Side, &p.Lots, &p.Entry, &entry, &p.Stop, &p.Target,
		&p.Exit, &exit, &p.Outcome, &p.PnL, &p.Contract, &p.Rate, &p.JournalID,
		&p.MAE, &p.MFE, &p.ClosedLots, &p.ClosedSum, &p.Realized, &p.Fee, &changed, &p.DemoID, &p.FirstStop, &p.Trail, &p.EvenAt, &p.Swap, &p.Swapped, &parted)
	p.EntryTime = time.UnixMilli(entry).UTC()
	p.Changed = time.UnixMilli(max(entry, changed)).UTC()
	p.Parted = time.UnixMilli(parted).UTC()
	if exit > 0 {
		t := time.UnixMilli(exit).UTC()
		p.ExitTime = &t
	}
	return p, err
}

func queryDemoOrders(db *sql.DB, where string, args ...any) ([]DemoOrder, error) {
	rows, err := db.Query(`SELECT `+demoOrderColumns+` FROM demo_orders WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DemoOrder{}
	for rows.Next() {
		o, err := scanDemoOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func queryDemoPositions(db *sql.DB, where string, args ...any) ([]DemoPosition, error) {
	rows, err := db.Query(`SELECT `+demoPositionColumns+` FROM demo_positions WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DemoPosition{}
	for rows.Next() {
		p, err := scanDemoPosition(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// DemoPending returns pending orders, every account's when owner is empty.
func (s *Store) DemoPending(owner string) ([]DemoOrder, error) {
	if owner == "" {
		return queryDemoOrders(s.db, `status=? ORDER BY id`, DemoPending)
	}
	return queryDemoOrders(s.db, `owner=? AND status=? ORDER BY id`, owner, DemoPending)
}

// DemoOpen returns open positions, every account's when owner is empty.
func (s *Store) DemoOpen(owner string) ([]DemoPosition, error) {
	if owner == "" {
		return queryDemoPositions(s.db, `outcome=? ORDER BY id`, DemoOpen)
	}
	return queryDemoPositions(s.db, `owner=? AND outcome=? ORDER BY id`, owner, DemoOpen)
}

// DemoHistory returns the closed positions of the demo owner is looking at,
// the latest first.
func (s *Store) DemoHistory(owner string, limit int) ([]DemoPosition, error) {
	return queryDemoPositions(s.db, `demo_id=(SELECT id FROM demos WHERE owner=? ORDER BY picked DESC, id DESC LIMIT 1)
		AND outcome<>? ORDER BY exit_ts DESC, id DESC LIMIT ?`, owner, DemoOpen, limit)
}

// DemoSymbols lists the symbols with a pending order or an open position:
// their prices have to stream whether or not anyone is looking at them.
func (s *Store) DemoSymbols() ([]string, error) {
	rows, err := s.db.Query(`SELECT symbol FROM demo_orders WHERE status=?
		UNION SELECT symbol FROM demo_positions WHERE outcome=?`, DemoPending, DemoOpen)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// demoActive counts what owner has the engine watching.
func demoActive(tx *sql.Tx, owner string) (int, error) {
	var n int
	err := tx.QueryRow(`SELECT (SELECT COUNT(*) FROM demo_orders WHERE owner=? AND status=?)
		+ (SELECT COUNT(*) FROM demo_positions WHERE owner=? AND outcome=?)`, owner, DemoPending, owner, DemoOpen).Scan(&n)
	return n, err
}

// AddDemoOrder records a pending order.
func (s *Store) AddDemoOrder(o DemoOrder) (DemoOrder, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return o, err
	}
	defer tx.Rollback()
	if _, err := demoReady(tx, o.Owner, o.DemoID); err != nil {
		return o, err
	}
	res, err := tx.Exec(`INSERT INTO demo_orders (owner, symbol, side, type, lots, price, stop, target, status, created, demo_id)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, o.Owner, o.Symbol, o.Side, o.Type, o.Lots, o.Price, o.Stop, o.Target, DemoPending, o.Created.UnixMilli(), o.DemoID)
	if err != nil {
		return o, err
	}
	if o.ID, err = res.LastInsertId(); err != nil {
		return o, err
	}
	o.Status, o.Changed = DemoPending, o.Created
	return o, tx.Commit()
}

// ErrDemoOver is returned for a trade in a demo that has ended.
var ErrDemoOver = errors.New("bu demo bitti; yeni işlem için yeni demo başlat")

// demoReady checks that owner's demo id takes trades and that there is room
// for one more, and returns the name its trades are filed under.
func demoReady(tx *sql.Tx, owner string, id int64) (string, error) {
	name, err := demoRunning(tx, owner, id)
	if err != nil {
		return "", err
	}
	n, err := demoActive(tx, owner)
	if err != nil {
		return "", err
	}
	if n >= MaxDemoOrders {
		return "", fmt.Errorf("en fazla %d açık emir ve pozisyon olabilir", MaxDemoOrders)
	}
	return name, nil
}

func demoRunning(tx *sql.Tx, owner string, id int64) (string, error) {
	var name, state string
	err := tx.QueryRow(`SELECT name, state FROM demos WHERE owner=? AND id=?`, owner, id).Scan(&name, &state)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", ErrNoDemo
	case err != nil:
		return "", err
	case state != DemoRunning:
		return "", ErrDemoOver
	}
	return name, nil
}

// CancelDemoOrder cancels a pending order.
func (s *Store) CancelDemoOrder(owner string, id int64, now time.Time) error {
	res, err := s.db.Exec(`UPDATE demo_orders SET status=?, done=? WHERE owner=? AND id=? AND status=?`,
		DemoCancelled, now.UnixMilli(), owner, id, DemoPending)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrDemoGone
	}
	return nil
}

// CancelDemoOrders cancels every pending order of one demo.
func (s *Store) CancelDemoOrders(id int64, now time.Time) error {
	_, err := s.db.Exec(`UPDATE demo_orders SET status=?, done=? WHERE demo_id=? AND status=?`, DemoCancelled, now.UnixMilli(), id, DemoPending)
	return err
}

// MoveDemoOrder changes a pending order's price, stop and target.
func (s *Store) MoveDemoOrder(owner string, id int64, price, stop, target float64, now time.Time) error {
	res, err := s.db.Exec(`UPDATE demo_orders SET price=?, stop=?, target=?, changed=? WHERE owner=? AND id=? AND status=?`,
		price, stop, target, now.UnixMilli(), owner, id, DemoPending)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrDemoGone
	}
	return nil
}

// OpenDemoPosition opens a position and writes it to the journal. orderID,
// when not 0, is the pending order it fills, which must still be pending.
func (s *Store) OpenDemoPosition(p DemoPosition, orderID int64) (DemoPosition, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	check := demoRunning // an order that waited has had its place counted
	if orderID == 0 {
		check = demoReady
	}
	account, err := check(tx, p.Owner, p.DemoID)
	if err != nil {
		return p, err
	}
	at := p.EntryTime.UnixMilli()
	// What the stop risks, in dollars, as the Journal sheet's Risk ($).
	var risk any
	if p.Stop > 0 {
		risk = round2(math.Abs(p.Entry-p.Stop) * p.Lots * p.Contract * p.Rate)
	}
	res, err := tx.Exec(`INSERT INTO journal_trades
		(owner, symbol, side, entry_ts, entry_price, stop_price, target_price, lots, outcome, source, account, risk_usd, created)
		VALUES (?,?,?,?,?,?,?,?,'open',?,?,?,?)`,
		p.Owner, p.Symbol, p.Side, at, p.Entry, p.Stop, p.Target, p.Lots, SourceDemo, account, risk, at)
	if err != nil {
		return p, err
	}
	if p.JournalID, err = res.LastInsertId(); err != nil {
		return p, err
	}
	res, err = tx.Exec(`INSERT INTO demo_positions (owner, symbol, side, lots, entry, entry_ts, stop, target, contract, rate, journal_id, mae, mfe, fee, demo_id, first_stop, swap)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, p.Owner, p.Symbol, p.Side, p.Lots, p.Entry, at, p.Stop, p.Target, p.Contract, p.Rate, p.JournalID,
		p.MAE, p.MFE, p.Fee, p.DemoID, p.Stop, p.Swap)
	if err != nil {
		return p, err
	}
	if p.ID, err = res.LastInsertId(); err != nil {
		return p, err
	}
	if orderID != 0 {
		res, err := tx.Exec(`UPDATE demo_orders SET status=?, done=?, position_id=? WHERE owner=? AND id=? AND status=?`,
			DemoFilled, at, p.ID, p.Owner, orderID, DemoPending)
		if err != nil {
			return p, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return p, ErrDemoGone
		}
	}
	p.Outcome, p.Changed, p.FirstStop = DemoOpen, p.EntryTime, p.Stop
	return p, tx.Commit()
}

// CloseDemoPosition closes what is left of an open position at price, books
// its P&L into the balance and closes its journal trade with the whole
// position's result: the average exit over every part, the total P&L, and the
// excursions. mae and mfe are the engine's, which it keeps more often than it
// writes; the stored ones stand in when they are 0. A position already closed
// is left alone and ErrDemoGone returned, so a stop and a click arriving
// together cannot book it twice.
func (s *Store) CloseDemoPosition(owner string, id int64, price float64, outcome string, now time.Time, mae, mfe float64) (DemoPosition, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return DemoPosition{}, err
	}
	defer tx.Rollback()
	p, err := scanDemoPosition(tx.QueryRow(`SELECT `+demoPositionColumns+` FROM demo_positions WHERE owner=? AND id=?`, owner, id))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && p.Outcome != DemoOpen) {
		return p, ErrDemoGone
	}
	if err != nil {
		return p, err
	}
	p.Stretch(mae)
	p.Stretch(mfe)
	p.Stretch(price)
	p.Booked = round2(p.PnLAt(price, now))
	p.PnL = round2(p.Realized + p.Booked)
	p.Swapped = round2(p.Swapped + p.Swap*float64(p.Nights(now))*p.Lots)
	p.Exit, p.Outcome = price, outcome
	if p.ClosedLots > 0 {
		p.Exit = (p.ClosedSum + p.Lots*price) / (p.ClosedLots + p.Lots)
		p.Lots += p.ClosedLots
	}
	t := now.UTC()
	p.ExitTime = &t
	if _, err := tx.Exec(`UPDATE demo_positions SET lots=?, exit=?, exit_ts=?, outcome=?, pnl=?, mae=?, mfe=?, swapped=? WHERE id=?`,
		p.Lots, p.Exit, t.UnixMilli(), outcome, p.PnL, p.MAE, p.MFE, p.Swapped, id); err != nil {
		return p, err
	}
	if _, err := tx.Exec(`UPDATE demos SET balance = balance + ? WHERE id=?`, p.Booked, p.DemoID); err != nil {
		return p, err
	}
	// The journal names how a trade ended the same way.
	if _, err := tx.Exec(`UPDATE journal_trades SET exit_ts=?, exit_price=?, outcome=?, pnl=?, mae_price=?, mfe_price=?
		WHERE owner=? AND id=? AND source=?`,
		t.UnixMilli(), p.Exit, outcome, p.PnL, p.MAE, p.MFE, owner, p.JournalID, SourceDemo); err != nil {
		return p, err
	}
	return p, tx.Commit()
}

// PartCloseDemoPosition closes lots of an open position at price, less than
// all of it, and books what that part made into the balance at once. The
// journal hears of it when the rest closes; its sums know of it meanwhile
// (BookTrades).
func (s *Store) PartCloseDemoPosition(owner string, id int64, lots, price float64, now time.Time) (DemoPosition, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return DemoPosition{}, err
	}
	defer tx.Rollback()
	p, err := scanDemoPosition(tx.QueryRow(`SELECT `+demoPositionColumns+` FROM demo_positions WHERE owner=? AND id=?`, owner, id))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && p.Outcome != DemoOpen) {
		return p, ErrDemoGone
	}
	if err != nil {
		return p, err
	}
	if !(lots > 0) || lots >= p.Lots {
		return p, fmt.Errorf("kısmi kapatma 0 ile %s lot arasında olmalı", lotsText(p.Lots))
	}
	part := p
	part.Lots = lots
	p.Booked = round2(part.PnLAt(price, now))
	p.Swapped = round2(p.Swapped + p.Swap*float64(p.Nights(now))*lots)
	p.Lots -= lots
	p.ClosedLots += lots
	p.ClosedSum += lots * price
	p.Realized = round2(p.Realized + p.Booked)
	p.Parted = now.UTC()
	if _, err := tx.Exec(`UPDATE demo_positions SET lots=?, closed_lots=?, closed_sum=?, realized=?, swapped=?, parted=? WHERE id=?`,
		p.Lots, p.ClosedLots, p.ClosedSum, p.Realized, p.Swapped, now.UnixMilli(), id); err != nil {
		return p, err
	}
	if _, err := tx.Exec(`UPDATE demos SET balance = balance + ? WHERE id=?`, p.Booked, p.DemoID); err != nil {
		return p, err
	}
	return p, tx.Commit()
}

// SetDemoExcursions writes an open position's MAE and MFE as the engine has
// them.
func (s *Store) SetDemoExcursions(id int64, mae, mfe float64) error {
	_, err := s.db.Exec(`UPDATE demo_positions SET mae=?, mfe=? WHERE id=? AND outcome=?`, mae, mfe, id, DemoOpen)
	return err
}

// SetDemoStop writes the stop the engine has moved by itself, and what is left of
// what moves it. A stop its owner has moved since is newer and stands.
func (s *Store) SetDemoStop(p DemoPosition) error {
	at := p.Changed.UnixMilli()
	_, err := s.db.Exec(`UPDATE demo_positions SET stop=?, even_at=?, changed=? WHERE id=? AND outcome=? AND changed<=?`,
		p.Stop, p.EvenAt, at, p.ID, DemoOpen, at)
	return err
}

func lotsText(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}

// SetDemoLevels moves an open position's stop and target. The journal keeps
// the stop the trade was opened with: that is the risk R is measured in.
func (s *Store) SetDemoLevels(owner string, id int64, stop, target float64, now time.Time) error {
	return s.SaveDemoLevels(owner, DemoPosition{ID: id, Stop: stop, Target: target}, now)
}

// SaveDemoLevels writes an open position's stop and target, and what moves the
// stop by itself.
func (s *Store) SaveDemoLevels(owner string, p DemoPosition, now time.Time) error {
	res, err := s.db.Exec(`UPDATE demo_positions SET stop=?, target=?, trail=?, even_at=?, changed=?, first_stop=CASE WHEN first_stop=0 THEN ? ELSE first_stop END
		WHERE owner=? AND id=? AND outcome=?`, p.Stop, p.Target, p.Trail, p.EvenAt, now.UnixMilli(), p.Stop, owner, p.ID, DemoOpen)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrDemoGone
	}
	return nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
