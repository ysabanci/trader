package store

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// demoSchema holds the demo account: play money traded at live prices. The
// account's balance moves only when a position closes, by what it made; the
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
  changed     INTEGER NOT NULL DEFAULT 0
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
  changed    INTEGER NOT NULL DEFAULT 0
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

// DemoAccount is the play-money balance.
type DemoAccount struct {
	Owner    string    `json:"-"`
	Currency string    `json:"currency"`
	Start    float64   `json:"start"`
	Balance  float64   `json:"balance"`
	Created  time.Time `json:"created"`
	// Fees says whose commission its trades pay: "" the firm of the prop
	// account being tracked, DemoNoFees nobody's, else a programme's as
	// "firm|program".
	Fees string `json:"fees"`
}

// DemoNoFees is the DemoAccount.Fees of an account that trades free of
// commission.
const DemoNoFees = "none"

// DemoOrder is a pending limit or stop order.
type DemoOrder struct {
	ID         int64      `json:"id"`
	Owner      string     `json:"-"`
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
// and closed. So P&L = (move × contract × rate − fee) × lots.
//
// MAE and MFE are the worst and the best price it could have closed at while
// open (the bid for a long, the ask for a short). A part closed early is
// booked at once: Lots is what is still open, ClosedLots what went before at
// ClosedSum ÷ ClosedLots on average, Realized what that made. Once the whole
// position is closed Lots is all of it again and Exit the average exit.
type DemoPosition struct {
	ID         int64      `json:"id"`
	Owner      string     `json:"-"`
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
	JournalID  int64      `json:"journalId,omitempty"`
	MAE        float64    `json:"mae,omitempty"`
	MFE        float64    `json:"mfe,omitempty"`
	ClosedLots float64    `json:"closedLots,omitempty"`
	ClosedSum  float64    `json:"-"`
	Realized   float64    `json:"realized,omitempty"`
	// Changed is when it was opened or its stop and target last moved, as
	// DemoOrder's.
	Changed time.Time `json:"-"`
}

// PnLAt is what the position makes if it closes at price, in the account's
// currency and with the commission for both ways taken off.
func (p DemoPosition) PnLAt(price float64) float64 {
	move := price - p.Entry
	if p.Side == "short" {
		move = -move
	}
	return (move*p.Contract*p.Rate - p.Fee) * p.Lots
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

// DemoAccountOf returns owner's demo account, ErrNoDemo if there is none.
func (s *Store) DemoAccountOf(owner string) (DemoAccount, error) {
	a := DemoAccount{Owner: owner}
	var created int64
	err := s.db.QueryRow(`SELECT currency, start_balance, balance, created, fees FROM demo_accounts WHERE owner=?`, owner).
		Scan(&a.Currency, &a.Start, &a.Balance, &created, &a.Fees)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNoDemo
	}
	a.Created = time.UnixMilli(created).UTC()
	return a, err
}

// SetDemoFees says whose commission owner's demo trades pay from now on.
func (s *Store) SetDemoFees(owner, fees string) error {
	res, err := s.db.Exec(`UPDATE demo_accounts SET fees=? WHERE owner=?`, fees, owner)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoDemo
	}
	return nil
}

// ResetDemo starts owner's demo account over at balance: the pending orders
// and the history go, the journal keeps what it recorded. It refuses while a
// position is open, which would otherwise be left in the journal with no
// way to close.
func (s *Store) ResetDemo(owner string, balance float64, now time.Time) (DemoAccount, error) {
	if !(balance > 0) || balance > 1e9 {
		return DemoAccount{}, errors.New("bakiye 0 ile 1 milyar arasında olmalı")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return DemoAccount{}, err
	}
	defer tx.Rollback()
	var open int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM demo_positions WHERE owner=? AND outcome=?`, owner, DemoOpen).Scan(&open); err != nil {
		return DemoAccount{}, err
	}
	if open > 0 {
		return DemoAccount{}, errors.New("önce açık pozisyonları kapat")
	}
	for _, q := range []string{`DELETE FROM demo_orders WHERE owner=?`, `DELETE FROM demo_positions WHERE owner=?`} {
		if _, err := tx.Exec(q, owner); err != nil {
			return DemoAccount{}, err
		}
	}
	if _, err := tx.Exec(`INSERT INTO demo_accounts (owner, currency, start_balance, balance, created) VALUES (?, 'USD', ?, ?, ?)
		ON CONFLICT(owner) DO UPDATE SET start_balance=excluded.start_balance, balance=excluded.balance, created=excluded.created`,
		owner, balance, balance, now.UnixMilli()); err != nil {
		return DemoAccount{}, err
	}
	if err := tx.Commit(); err != nil {
		return DemoAccount{}, err
	}
	return s.DemoAccountOf(owner)
}

const demoOrderColumns = `id, owner, symbol, side, type, lots, price, stop, target, status, created, done, position_id, changed`

func scanDemoOrder(sc scanner) (DemoOrder, error) {
	var o DemoOrder
	var created, done, changed int64
	err := sc.Scan(&o.ID, &o.Owner, &o.Symbol, &o.Side, &o.Type, &o.Lots, &o.Price, &o.Stop, &o.Target,
		&o.Status, &created, &done, &o.PositionID, &changed)
	o.Created = time.UnixMilli(created).UTC()
	o.Changed = time.UnixMilli(max(created, changed)).UTC()
	if done > 0 {
		t := time.UnixMilli(done).UTC()
		o.Done = &t
	}
	return o, err
}

const demoPositionColumns = `id, owner, symbol, side, lots, entry, entry_ts, stop, target, exit, exit_ts,
	outcome, pnl, contract, rate, journal_id, mae, mfe, closed_lots, closed_sum, realized, fee, changed`

func scanDemoPosition(sc scanner) (DemoPosition, error) {
	var p DemoPosition
	var entry, exit, changed int64
	err := sc.Scan(&p.ID, &p.Owner, &p.Symbol, &p.Side, &p.Lots, &p.Entry, &entry, &p.Stop, &p.Target,
		&p.Exit, &exit, &p.Outcome, &p.PnL, &p.Contract, &p.Rate, &p.JournalID,
		&p.MAE, &p.MFE, &p.ClosedLots, &p.ClosedSum, &p.Realized, &p.Fee, &changed)
	p.EntryTime = time.UnixMilli(entry).UTC()
	p.Changed = time.UnixMilli(max(entry, changed)).UTC()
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

// DemoHistory returns owner's closed positions, the latest first.
func (s *Store) DemoHistory(owner string, limit int) ([]DemoPosition, error) {
	return queryDemoPositions(s.db, `owner=? AND outcome<>? ORDER BY exit_ts DESC, id DESC LIMIT ?`, owner, DemoOpen, limit)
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
	if err := demoReady(tx, o.Owner); err != nil {
		return o, err
	}
	res, err := tx.Exec(`INSERT INTO demo_orders (owner, symbol, side, type, lots, price, stop, target, status, created)
		VALUES (?,?,?,?,?,?,?,?,?,?)`, o.Owner, o.Symbol, o.Side, o.Type, o.Lots, o.Price, o.Stop, o.Target, DemoPending, o.Created.UnixMilli())
	if err != nil {
		return o, err
	}
	if o.ID, err = res.LastInsertId(); err != nil {
		return o, err
	}
	o.Status, o.Changed = DemoPending, o.Created
	return o, tx.Commit()
}

// demoReady checks owner has an account with room for one more order.
func demoReady(tx *sql.Tx, owner string) error {
	var one int
	if err := tx.QueryRow(`SELECT 1 FROM demo_accounts WHERE owner=?`, owner).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoDemo
		}
		return err
	}
	n, err := demoActive(tx, owner)
	if err != nil {
		return err
	}
	if n >= MaxDemoOrders {
		return fmt.Errorf("en fazla %d açık emir ve pozisyon olabilir", MaxDemoOrders)
	}
	return nil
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
	if orderID == 0 {
		if err := demoReady(tx, p.Owner); err != nil {
			return p, err
		}
	}
	at := p.EntryTime.UnixMilli()
	// What the stop risks, in dollars, as the Journal sheet's Risk ($).
	var risk any
	if p.Stop > 0 {
		risk = round2(math.Abs(p.Entry-p.Stop) * p.Lots * p.Contract * p.Rate)
	}
	res, err := tx.Exec(`INSERT INTO journal_trades
		(owner, symbol, side, entry_ts, entry_price, stop_price, target_price, lots, outcome, source, account, risk_usd, created)
		VALUES (?,?,?,?,?,?,?,?,'open',?,'Demo',?,?)`,
		p.Owner, p.Symbol, p.Side, at, p.Entry, p.Stop, p.Target, p.Lots, SourceDemo, risk, at)
	if err != nil {
		return p, err
	}
	if p.JournalID, err = res.LastInsertId(); err != nil {
		return p, err
	}
	res, err = tx.Exec(`INSERT INTO demo_positions (owner, symbol, side, lots, entry, entry_ts, stop, target, contract, rate, journal_id, mae, mfe, fee)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, p.Owner, p.Symbol, p.Side, p.Lots, p.Entry, at, p.Stop, p.Target, p.Contract, p.Rate, p.JournalID,
		p.MAE, p.MFE, p.Fee)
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
	p.Outcome, p.Changed = DemoOpen, p.EntryTime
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
	rest := round2(p.PnLAt(price))
	p.PnL = round2(p.Realized + rest)
	p.Exit, p.Outcome = price, outcome
	if p.ClosedLots > 0 {
		p.Exit = (p.ClosedSum + p.Lots*price) / (p.ClosedLots + p.Lots)
		p.Lots += p.ClosedLots
	}
	t := now.UTC()
	p.ExitTime = &t
	if _, err := tx.Exec(`UPDATE demo_positions SET lots=?, exit=?, exit_ts=?, outcome=?, pnl=?, mae=?, mfe=? WHERE id=?`,
		p.Lots, p.Exit, t.UnixMilli(), outcome, p.PnL, p.MAE, p.MFE, id); err != nil {
		return p, err
	}
	if _, err := tx.Exec(`UPDATE demo_accounts SET balance = balance + ? WHERE owner=?`, rest, owner); err != nil {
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
// journal hears of it when the rest closes.
func (s *Store) PartCloseDemoPosition(owner string, id int64, lots, price float64) (DemoPosition, error) {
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
	made := round2(part.PnLAt(price))
	p.Lots -= lots
	p.ClosedLots += lots
	p.ClosedSum += lots * price
	p.Realized = round2(p.Realized + made)
	if _, err := tx.Exec(`UPDATE demo_positions SET lots=?, closed_lots=?, closed_sum=?, realized=? WHERE id=?`,
		p.Lots, p.ClosedLots, p.ClosedSum, p.Realized, id); err != nil {
		return p, err
	}
	if _, err := tx.Exec(`UPDATE demo_accounts SET balance = balance + ? WHERE owner=?`, made, owner); err != nil {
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

func lotsText(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}

// SetDemoLevels moves an open position's stop and target. The journal keeps
// the stop the trade was opened with: that is the risk R is measured in.
func (s *Store) SetDemoLevels(owner string, id int64, stop, target float64, now time.Time) error {
	res, err := s.db.Exec(`UPDATE demo_positions SET stop=?, target=?, changed=? WHERE owner=? AND id=? AND outcome=?`,
		stop, target, now.UnixMilli(), owner, id, DemoOpen)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrDemoGone
	}
	return nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
