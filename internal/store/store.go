// Package store persists the trade ledger and caches downloaded candles in SQLite.
package store

import (
	"database/sql"
	"fmt"
	"sort"
	"time"

	"trader/internal/market"

	_ "modernc.org/sqlite" // pure-Go driver, no cgo
)

const schema = `
CREATE TABLE IF NOT EXISTS candles (
  provider TEXT NOT NULL,
  symbol   TEXT NOT NULL,
  interval TEXT NOT NULL,
  ts       INTEGER NOT NULL,
  o REAL NOT NULL, h REAL NOT NULL, l REAL NOT NULL, c REAL NOT NULL, v REAL NOT NULL,
  PRIMARY KEY (provider, symbol, interval, ts)
) WITHOUT ROWID;

-- Which windows have actually been downloaded, as merged half-open [start, end)
-- spans. Without this the cache cannot tell "the provider has no bars here"
-- apart from "we never asked", so a hole in the middle of a series would never
-- be noticed or refilled.
CREATE TABLE IF NOT EXISTS candle_ranges (
  provider TEXT NOT NULL,
  symbol   TEXT NOT NULL,
  interval TEXT NOT NULL,
  start_ts INTEGER NOT NULL,
  end_ts   INTEGER NOT NULL,
  PRIMARY KEY (provider, symbol, interval, start_ts)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS trades (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  ts     INTEGER NOT NULL,
  symbol TEXT NOT NULL,
  side   TEXT NOT NULL,
  qty    REAL NOT NULL,
  price  REAL NOT NULL,
  fee    REAL NOT NULL DEFAULT 0,
  note   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS trades_symbol_ts ON trades (symbol, ts);
`

// Store is the application's SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (creating if needed) the database at path and applies the schema.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	// The driver serializes writes anyway; a small pool avoids SQLITE_BUSY churn.
	db.SetMaxOpenConns(4)
	if _, err := db.Exec(schema + terminalSchema + propSchema + journalSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migration: %w", err)
	}
	return &Store{db: db}, nil
}

// migrate adds columns to tables that already exist. CREATE TABLE IF NOT EXISTS
// silently does nothing to a table that is already there, so a field added to a
// schema after a database was created would never appear in it.
func migrate(db *sql.DB) error {
	for _, m := range []struct{ table, column, def string }{
		{"journal_trades", "lots", "REAL NOT NULL DEFAULT 0"},
	} {
		has, err := hasColumn(db, m.table, m.column)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := db.Exec(fmt.Sprintf(
			"ALTER TABLE %s ADD COLUMN %s %s", m.table, m.column, m.def)); err != nil {
			return fmt.Errorf("%s.%s: %w", m.table, m.column, err)
		}
	}
	return nil
}

func hasColumn(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notNull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, rows.Err()
		}
	}
	return false, rows.Err()
}

// Close releases the database handle.
func (s *Store) Close() error { return s.db.Close() }

// PutCandles upserts candles for one series.
func (s *Store) PutCandles(provider, symbol string, iv market.Interval, cs []market.Candle) error {
	if len(cs) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO candles (provider,symbol,interval,ts,o,h,l,c,v)
		VALUES (?,?,?,?,?,?,?,?,?)
		ON CONFLICT (provider,symbol,interval,ts) DO UPDATE SET
		  o=excluded.o, h=excluded.h, l=excluded.l, c=excluded.c, v=excluded.v`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, c := range cs {
		if _, err := stmt.Exec(provider, symbol, string(iv), c.Time.UnixMilli(), c.Open, c.High, c.Low, c.Close, c.Volume); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetCandles returns cached candles in [start, end), ascending by time.
func (s *Store) GetCandles(provider, symbol string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	rows, err := s.db.Query(
		`SELECT ts,o,h,l,c,v FROM candles
		 WHERE provider=? AND symbol=? AND interval=? AND ts>=? AND ts<?
		 ORDER BY ts`,
		provider, symbol, string(iv), start.UnixMilli(), end.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []market.Candle
	for rows.Next() {
		var ms int64
		var c market.Candle
		if err := rows.Scan(&ms, &c.Open, &c.High, &c.Low, &c.Close, &c.Volume); err != nil {
			return nil, err
		}
		c.Time = time.UnixMilli(ms).UTC()
		out = append(out, c)
	}
	return out, rows.Err()
}

// Span is a half-open time window [Start, End).
type Span struct {
	Start time.Time
	End   time.Time
}

// MarkCovered records that [start, end) has been downloaded for a series,
// merging it into the spans already stored. Touching spans are merged so the
// table stays small no matter how many windows are requested.
func (s *Store) MarkCovered(provider, symbol string, iv market.Interval, start, end time.Time) error {
	if !start.Before(end) {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	spans, err := coveredTx(tx, provider, symbol, iv)
	if err != nil {
		return err
	}
	spans = mergeSpans(append(spans, Span{start, end}))

	if _, err := tx.Exec(`DELETE FROM candle_ranges WHERE provider=? AND symbol=? AND interval=?`,
		provider, symbol, string(iv)); err != nil {
		return err
	}
	for _, sp := range spans {
		if _, err := tx.Exec(
			`INSERT INTO candle_ranges (provider,symbol,interval,start_ts,end_ts) VALUES (?,?,?,?,?)`,
			provider, symbol, string(iv), sp.Start.UnixMilli(), sp.End.UnixMilli()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Covered returns the merged downloaded spans for a series, oldest first.
func (s *Store) Covered(provider, symbol string, iv market.Interval) ([]Span, error) {
	rows, err := s.db.Query(
		`SELECT start_ts,end_ts FROM candle_ranges
		 WHERE provider=? AND symbol=? AND interval=? ORDER BY start_ts`,
		provider, symbol, string(iv))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSpans(rows)
}

// Missing returns the parts of [start, end) that have never been downloaded.
func (s *Store) Missing(provider, symbol string, iv market.Interval, start, end time.Time) ([]Span, error) {
	covered, err := s.Covered(provider, symbol, iv)
	if err != nil {
		return nil, err
	}
	return subtract(Span{start, end}, covered), nil
}

func coveredTx(tx *sql.Tx, provider, symbol string, iv market.Interval) ([]Span, error) {
	rows, err := tx.Query(
		`SELECT start_ts,end_ts FROM candle_ranges
		 WHERE provider=? AND symbol=? AND interval=? ORDER BY start_ts`,
		provider, symbol, string(iv))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSpans(rows)
}

func scanSpans(rows *sql.Rows) ([]Span, error) {
	var out []Span
	for rows.Next() {
		var a, b int64
		if err := rows.Scan(&a, &b); err != nil {
			return nil, err
		}
		out = append(out, Span{time.UnixMilli(a).UTC(), time.UnixMilli(b).UTC()})
	}
	return out, rows.Err()
}

// mergeSpans sorts spans and folds overlapping or touching ones together.
func mergeSpans(spans []Span) []Span {
	if len(spans) == 0 {
		return nil
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].Start.Before(spans[j].Start) })
	out := []Span{spans[0]}
	for _, sp := range spans[1:] {
		last := &out[len(out)-1]
		if sp.Start.After(last.End) {
			out = append(out, sp)
			continue
		}
		if sp.End.After(last.End) {
			last.End = sp.End
		}
	}
	return out
}

// subtract returns the parts of want not covered by the (merged, sorted) spans.
func subtract(want Span, covered []Span) []Span {
	var out []Span
	cursor := want.Start
	for _, sp := range covered {
		if !sp.End.After(cursor) {
			continue
		}
		if !sp.Start.Before(want.End) {
			break
		}
		if sp.Start.After(cursor) {
			out = append(out, Span{cursor, minTime(sp.Start, want.End)})
		}
		if sp.End.After(cursor) {
			cursor = sp.End
		}
		if !cursor.Before(want.End) {
			return out
		}
	}
	if cursor.Before(want.End) {
		out = append(out, Span{cursor, want.End})
	}
	return out
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// CandleRange reports the cached time span for a series. ok is false when the
// series has never been downloaded.
func (s *Store) CandleRange(provider, symbol string, iv market.Interval) (first, last time.Time, ok bool, err error) {
	var lo, hi sql.NullInt64
	err = s.db.QueryRow(
		`SELECT MIN(ts), MAX(ts) FROM candles WHERE provider=? AND symbol=? AND interval=?`,
		provider, symbol, string(iv)).Scan(&lo, &hi)
	if err != nil {
		return time.Time{}, time.Time{}, false, err
	}
	if !lo.Valid || !hi.Valid {
		return time.Time{}, time.Time{}, false, nil
	}
	return time.UnixMilli(lo.Int64).UTC(), time.UnixMilli(hi.Int64).UTC(), true, nil
}

// Trade is one ledger entry: a fill the user actually made.
type Trade struct {
	ID     int64     `json:"id"`
	Time   time.Time `json:"time"`
	Symbol string    `json:"symbol"`
	Side   string    `json:"side"` // "buy" or "sell"
	Qty    float64   `json:"qty"`
	Price  float64   `json:"price"`
	Fee    float64   `json:"fee"`
	Note   string    `json:"note"`
}

// AddTrade appends a fill to the ledger and returns its id.
func (s *Store) AddTrade(t Trade) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO trades (ts,symbol,side,qty,price,fee,note) VALUES (?,?,?,?,?,?,?)`,
		t.Time.UTC().UnixMilli(), t.Symbol, t.Side, t.Qty, t.Price, t.Fee, t.Note)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Trades returns the whole ledger, oldest first.
func (s *Store) Trades() ([]Trade, error) {
	rows, err := s.db.Query(`SELECT id,ts,symbol,side,qty,price,fee,note FROM trades ORDER BY ts, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Trade{}
	for rows.Next() {
		var t Trade
		var ms int64
		if err := rows.Scan(&t.ID, &ms, &t.Symbol, &t.Side, &t.Qty, &t.Price, &t.Fee, &t.Note); err != nil {
			return nil, err
		}
		t.Time = time.UnixMilli(ms).UTC()
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteTrade removes one ledger entry.
func (s *Store) DeleteTrade(id int64) error {
	res, err := s.db.Exec(`DELETE FROM trades WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("trade %d not found", id)
	}
	return nil
}
