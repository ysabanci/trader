package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"trader/internal/journal"
)

// journalSchema stores the trades the user recorded by hand, on replay or live.
//
// Only what was observed is stored. R, the session and the planned reward are
// derived on read instead, so correcting the arithmetic reaches trades that were
// recorded before the correction.
const journalSchema = `
CREATE TABLE IF NOT EXISTS journal_trades (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  owner        TEXT NOT NULL DEFAULT '',
  symbol       TEXT NOT NULL,
  interval     TEXT NOT NULL DEFAULT '',
  side         TEXT NOT NULL,
  entry_ts     INTEGER NOT NULL,
  entry_price  REAL NOT NULL,
  stop_price   REAL NOT NULL,
  target_price REAL NOT NULL DEFAULT 0,
  exit_ts      INTEGER NOT NULL DEFAULT 0,
  exit_price   REAL NOT NULL DEFAULT 0,
  outcome      TEXT NOT NULL DEFAULT 'open',
  mae_price    REAL NOT NULL DEFAULT 0,
  risk_pct     REAL NOT NULL DEFAULT 0,
  lots         REAL NOT NULL DEFAULT 0,
  setup        TEXT NOT NULL DEFAULT '',
  note         TEXT NOT NULL DEFAULT '',
  source       TEXT NOT NULL DEFAULT '',
  account      TEXT NOT NULL DEFAULT '',
  session_tag  TEXT NOT NULL DEFAULT '',
  bias         TEXT NOT NULL DEFAULT '',
  overnight    TEXT NOT NULL DEFAULT '',
  rules_ok     TEXT NOT NULL DEFAULT '',
  emotion      TEXT NOT NULL DEFAULT '',
  lesson       TEXT NOT NULL DEFAULT '',
  shot         TEXT NOT NULL DEFAULT '',
  mfe_price    REAL NOT NULL DEFAULT 0,
  pnl          REAL,
  risk_usd     REAL,
  book         TEXT NOT NULL DEFAULT '',
  rule_version TEXT NOT NULL DEFAULT '',
  sample       TEXT NOT NULL DEFAULT '',
  manual_r     REAL,
  mfe_r        REAL,
  created      INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS journal_entry ON journal_trades (entry_ts DESC);
`

const journalColumns = `id, symbol, interval, side, entry_ts, entry_price, stop_price,
	target_price, exit_ts, exit_price, outcome, mae_price, risk_pct, lots, setup, note, source,
	account, session_tag, bias, overnight, rules_ok, emotion, lesson, shot, mfe_price, pnl, risk_usd,
	book, rule_version, sample, manual_r, mfe_r, created`

// JournalQuery narrows the journal.
type JournalQuery struct {
	Symbol  string
	Setup   string
	Outcome string
	Limit   int
}

// JournalTrades returns recorded trades, newest entry first.
func (s *Store) JournalTrades(owner string, q JournalQuery) ([]journal.Trade, error) {
	sqlStr := `SELECT ` + journalColumns + ` FROM journal_trades WHERE owner = ?`
	args := []any{owner}
	if q.Symbol != "" {
		sqlStr += ` AND symbol = ?`
		args = append(args, q.Symbol)
	}
	if q.Setup != "" {
		sqlStr += ` AND setup = ?`
		args = append(args, q.Setup)
	}
	if q.Outcome != "" {
		sqlStr += ` AND outcome = ?`
		args = append(args, q.Outcome)
	}
	sqlStr += ` ORDER BY entry_ts DESC, id DESC`
	if q.Limit > 0 {
		sqlStr += ` LIMIT ?`
		args = append(args, q.Limit)
	}

	rows, err := s.db.Query(sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []journal.Trade{}
	for rows.Next() {
		t, err := scanTrade(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// BookTrades is owner's whole journal and, beside its trades, what moved a demo's
// balance with none there to show for it (journal.Trade.Gone): a demo trade deleted
// from the Journal, what was taken of one still open, and a funded account's payouts.
// The Journal's sums are made of all of it, so a demo is worth there what it is worth
// on every other page. An ended demo none of whose trades is kept is out of the Journal
// altogether.
func (s *Store) BookTrades(owner string) ([]journal.Trade, error) {
	out, err := s.JournalTrades(owner, JournalQuery{})
	if err != nil {
		return nil, err
	}
	const kept = `(d.state=?2 OR d.name IN (SELECT account FROM journal_trades WHERE owner=?1 AND source=?3))`
	rows, err := s.db.Query(`SELECT d.name, p.symbol, p.side, p.entry_ts, p.outcome,
			CASE WHEN p.outcome=?4 THEN p.parted ELSE p.exit_ts END, CASE WHEN p.outcome=?4 THEN p.realized ELSE p.pnl END
		FROM demo_positions p JOIN demos d ON d.id=p.demo_id
		WHERE p.owner=?1 AND `+kept+`
			AND CASE WHEN p.outcome=?4 THEN p.realized<>0 ELSE NOT EXISTS (SELECT 1 FROM journal_trades j WHERE j.id=p.journal_id AND j.source=?3) END
		ORDER BY 6, p.id`, owner, DemoRunning, SourceDemo, DemoOpen)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		t := journal.Trade{Source: SourceDemo, Gone: journal.GoneDeleted}
		var entry, end int64
		var pnl float64
		if err := rows.Scan(&t.Account, &t.Symbol, &t.Side, &entry, &t.Outcome, &end, &pnl); err != nil {
			return nil, err
		}
		if t.Outcome == DemoOpen {
			t.Gone = journal.GonePart
		}
		t.EntryTime, t.ExitTime, t.PnL = time.UnixMilli(entry).UTC(), time.UnixMilli(end).UTC(), &pnl
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	paid, err := s.db.Query(`SELECT d.name, o.at, o.amount FROM demo_payouts o JOIN demos d ON d.id=o.demo_id
		WHERE o.owner=?1 AND `+kept+` ORDER BY o.at, o.id`, owner, DemoRunning, SourceDemo)
	if err != nil {
		return nil, err
	}
	defer paid.Close()
	for paid.Next() {
		t := journal.Trade{Source: SourceDemo, Gone: journal.GonePayout, Outcome: journal.OutcomeManual}
		var at int64
		if err := paid.Scan(&t.Account, &at, &t.Taken); err != nil {
			return nil, err
		}
		t.EntryTime = time.UnixMilli(at).UTC()
		t.ExitTime = t.EntryTime
		out = append(out, t)
	}
	return out, paid.Err()
}

func scanTrade(sc scanner) (journal.Trade, error) {
	var t journal.Trade
	var entryTS, exitTS, created int64
	var pnl, risk, manualR, mfeR sql.NullFloat64
	err := sc.Scan(&t.ID, &t.Symbol, &t.Interval, &t.Side, &entryTS, &t.EntryPrice, &t.StopPrice,
		&t.TargetPrice, &exitTS, &t.ExitPrice, &t.Outcome, &t.MAEPrice, &t.RiskPct, &t.Lots,
		&t.Setup, &t.Note, &t.Source,
		&t.Account, &t.SessionTag, &t.Bias, &t.Overnight, &t.RulesOK, &t.Emotion, &t.Lesson, &t.Shot, &t.MFEPrice,
		&pnl, &risk, &t.Book, &t.RuleVersion, &t.Sample, &manualR, &mfeR, &created)
	if err != nil {
		return t, err
	}
	if pnl.Valid {
		t.PnL = &pnl.Float64
	}
	if risk.Valid {
		t.RiskUSD = &risk.Float64
	}
	if manualR.Valid {
		t.ManualR = &manualR.Float64
	}
	if mfeR.Valid {
		t.MFER = &mfeR.Float64
	}
	t.EntryTime = time.UnixMilli(entryTS).UTC()
	if exitTS > 0 {
		t.ExitTime = time.UnixMilli(exitTS).UTC()
	}
	t.Created = time.UnixMilli(created).UTC()
	t.Enrich()
	return t, nil
}

// SaveJournalTrade inserts or updates one recorded trade.
func (s *Store) SaveJournalTrade(owner string, t journal.Trade) (journal.Trade, error) {
	if err := t.Validate(); err != nil {
		return journal.Trade{}, err
	}
	if t.Outcome == "" {
		t.Outcome = journal.OutcomeOpen
	}
	if t.Source != SourceDemo && t.Book == "" {
		var err error
		if t.Account, err = handAccount(s.db, owner, t.Account); err != nil {
			return journal.Trade{}, err
		}
	}
	args := journalArgs(t)

	if t.ID == 0 {
		if err := s.room("journal_trades", "", owner, "", 1, MaxJournalTrades, 0, 0, "işlem"); err != nil {
			return journal.Trade{}, err
		}
		id, err := insertJournalTrade(s.db, owner, args, time.Now().UTC())
		if err != nil {
			return journal.Trade{}, err
		}
		t.ID = id
		t.Enrich()
		return t, nil
	}

	res, err := s.db.Exec(`UPDATE journal_trades SET
		symbol=?, interval=?, side=?, entry_ts=?, entry_price=?, stop_price=?,
		target_price=?, exit_ts=?, exit_price=?, outcome=?, mae_price=?, risk_pct=?, lots=?,
		setup=?, note=?,
		account=?, session_tag=?, bias=?, overnight=?, rules_ok=?, emotion=?, lesson=?, shot=?, mfe_price=?,
		pnl=?, risk_usd=?,
		book=?, rule_version=?, sample=?, manual_r=?, mfe_r=?
		WHERE owner=? AND id=?`, append(args, owner, t.ID)...)
	if err != nil {
		return journal.Trade{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return journal.Trade{}, fmt.Errorf("işlem bulunamadı: %d", t.ID)
	}
	t.Enrich()
	return t, nil
}

// journalArgs is a trade's columns in the order the insert and the update
// write them.
func journalArgs(t journal.Trade) []any {
	var exitTS int64
	if !t.ExitTime.IsZero() {
		exitTS = t.ExitTime.UnixMilli()
	}
	return []any{
		t.Symbol, t.Interval, t.Side, t.EntryTime.UnixMilli(), t.EntryPrice, t.StopPrice,
		t.TargetPrice, exitTS, t.ExitPrice, t.Outcome, t.MAEPrice, t.RiskPct, t.Lots,
		t.Setup, t.Note,
		t.Account, t.SessionTag, t.Bias, t.Overnight, t.RulesOK, t.Emotion, t.Lesson, t.Shot, t.MFEPrice,
		nullable(t.PnL), nullable(t.RiskUSD),
		t.Book, t.RuleVersion, t.Sample, nullable(t.ManualR), nullable(t.MFER),
	}
}

func insertJournalTrade(db execer, owner string, args []any, now time.Time) (int64, error) {
	res, err := db.Exec(`INSERT INTO journal_trades
		(symbol, interval, side, entry_ts, entry_price, stop_price,
		 target_price, exit_ts, exit_price, outcome, mae_price, risk_pct, lots, setup, note,
		 account, session_tag, bias, overnight, rules_ok, emotion, lesson, shot, mfe_price, pnl, risk_usd,
		 book, rule_version, sample, manual_r, mfe_r,
		 created, owner)
		VALUES (?,?,?,?,?,?, ?,?,?,?,?,?,?,?,?, ?,?,?,?,?,?,?,?,?,?,?, ?,?,?,?,?, ?,?)`,
		append(args, now.UnixMilli(), owner)...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ImportJournalTrades records trades read from a workbook: all of them, or
// none when one fails. An import that stopped halfway would leave the trader
// to work out which rows made it.
func (s *Store) ImportJournalTrades(owner string, ts []journal.Trade) error {
	if err := s.room("journal_trades", "", owner, "", len(ts), MaxJournalTrades, 0, 0, "işlem"); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	accounts := map[string]string{}
	for _, t := range ts {
		if err := t.Validate(); err != nil {
			return err
		}
		if t.Outcome == "" {
			t.Outcome = journal.OutcomeOpen
		}
		if t.Book == "" {
			name, ok := accounts[t.Account]
			if !ok {
				if name, err = handAccount(tx, owner, t.Account); err != nil {
					return err
				}
				accounts[t.Account] = name
			}
			t.Account = name
		}
		if _, err := insertJournalTrade(tx, owner, journalArgs(t), now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// nullable stores a missing figure as NULL rather than as a zero, which would
// read back as a breakeven.
func nullable(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

// JournalTrade returns one trade by id.
func (s *Store) JournalTrade(owner string, id int64) (journal.Trade, error) {
	row := s.db.QueryRow(`SELECT `+journalColumns+` FROM journal_trades WHERE owner = ? AND id = ?`, owner, id)
	t, err := scanTrade(row)
	if errors.Is(err, sql.ErrNoRows) {
		return journal.Trade{}, fmt.Errorf("işlem bulunamadı: %d", id)
	}
	return t, err
}

// DeleteJournalTrade removes one recorded trade.
func (s *Store) DeleteJournalTrade(owner string, id int64) error {
	res, err := s.db.Exec(`DELETE FROM journal_trades WHERE owner = ? AND id = ?`, owner, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("işlem bulunamadı: %d", id)
	}
	return nil
}

// JournalSetups lists the setup tags already used, so the form can offer them
// instead of inviting a fresh spelling of the same idea every time.
func (s *Store) JournalSetups(owner string) ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT setup FROM journal_trades
		WHERE owner = ? AND setup <> '' ORDER BY setup`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// OpenJournalSymbols lists the symbols of open, sized trades entered since
// since, across every account. A live position has to be priced even when no
// list or chart shows its symbol: that is what the prop panel floats.
func (s *Store) OpenJournalSymbols(since time.Time) ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT symbol FROM journal_trades
		WHERE outcome = 'open' AND lots > 0 AND entry_ts >= ?`, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var sym string
		if err := rows.Scan(&sym); err != nil {
			return nil, err
		}
		out = append(out, sym)
	}
	return out, rows.Err()
}
