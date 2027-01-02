// Package store persists the trade ledger and caches downloaded candles in SQLite.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"trader/internal/level"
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

-- owner is the signed-in email. Market data is shared, but everything a person
-- records is theirs: an empty owner means a row from before accounts existed
-- and is claimed once, at startup, by the configured default user.
CREATE TABLE IF NOT EXISTS trades (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  owner  TEXT NOT NULL DEFAULT '',
  ts     INTEGER NOT NULL,
  symbol TEXT NOT NULL,
  side   TEXT NOT NULL,
  qty    REAL NOT NULL,
  price  REAL NOT NULL,
  fee    REAL NOT NULL DEFAULT 0,
  note   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS trades_symbol_ts ON trades (symbol, ts);

-- One-off data migrations already applied, by name. A deletion leaves nothing
-- behind to recognise it by, the way an added column does, so without a
-- marker it would run again on every start.
CREATE TABLE IF NOT EXISTS migrations (
  name    TEXT PRIMARY KEY,
  applied INTEGER NOT NULL
) WITHOUT ROWID;
`

// ownedTables are the ones holding a person's own work. Market data
// (candles, candle_ranges) and headlines (news) stay shared: two people
// following the same instrument should not cause it to be downloaded twice.
var ownedTables = []string{
	"watchlist", "drawings", "journal_trades", "prop_profiles", "snapshots", "trades", "alerts",
}

// Store is the application's SQLite database.
type Store struct {
	db *sql.DB
	// path is kept so backups can be named after the database they came from.
	path string
	// owned names the tables filed by owner (OwnerRows), read once.
	owned     []string
	ownedOnce sync.Once
}

// Open opens (creating if needed) the database at path and applies the schema.
func Open(path string) (*Store, error) {
	// Transactions begin IMMEDIATE: they take the write lock at BEGIN, waiting
	// for it as busy_timeout allows. Begun deferred, one that reads before it
	// writes holds a snapshot SQLite cannot turn into a write once another
	// connection has written, and fails at once with "database is locked"
	// (SQLITE_BUSY_SNAPSHOT) — busy_timeout does not apply. Every transaction
	// here writes, and none writes outside itself while open.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	// The driver serializes writes anyway; a small pool avoids SQLITE_BUSY churn.
	db.SetMaxOpenConns(4)
	if _, err := db.Exec(schema + terminalSchema + propSchema + propRulesSchema + journalSchema + newsSourceSchema + usersSchema + registrationsSchema + alertsSchema + calendarSchema + demoSchema + demosSchema + outboxSchema + telegramSchema + pushSchema + activitySchema + levelsSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migration: %w", err)
	}
	if err := migrateUsers(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migration (users): %w", err)
	}
	if err := runOnce(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migration (once): %w", err)
	}
	return &Store{db: db, path: path}, nil
}

// migrate adds columns to tables that already exist. CREATE TABLE IF NOT EXISTS
// silently does nothing to a table that is already there, so a field added to a
// schema after a database was created would never appear in it.
func migrate(db *sql.DB) error {
	for _, m := range []struct{ table, column, def string }{
		{"journal_trades", "lots", "REAL NOT NULL DEFAULT 0"},
		// Who wrote a trade: empty for one recorded by hand, "demo" for one
		// the demo account opened.
		{"journal_trades", "source", "TEXT NOT NULL DEFAULT ''"},
		// The Journal sheet's columns.
		{"journal_trades", "account", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "session_tag", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "bias", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "overnight", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "rules_ok", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "emotion", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "lesson", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "shot", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "mfe_price", "REAL NOT NULL DEFAULT 0"},
		{"journal_trades", "pnl", "REAL"},
		{"journal_trades", "risk_usd", "REAL"},
		// The Backtest sheet's columns.
		{"journal_trades", "book", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "rule_version", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "sample", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "manual_r", "REAL"},
		{"journal_trades", "mfe_r", "REAL"},
		// Tables keyed by their own id take the column directly.
		{"drawings", "owner", "TEXT NOT NULL DEFAULT ''"},
		// The space a drawing belongs to. Empty is the chart a person draws on
		// by hand; a named one holds what the detector produced, so machine
		// output never lands among the objects somebody placed deliberately.
		{"drawings", "space", "TEXT NOT NULL DEFAULT ''"},
		{"journal_trades", "owner", "TEXT NOT NULL DEFAULT ''"},
		{"snapshots", "owner", "TEXT NOT NULL DEFAULT ''"},
		{"trades", "owner", "TEXT NOT NULL DEFAULT ''"},
		// The language a request was made in: what is written back is in it.
		{"registrations", "lang", "TEXT NOT NULL DEFAULT ''"},
		// The demo account's excursions and partial closes.
		{"demo_positions", "mae", "REAL NOT NULL DEFAULT 0"},
		{"demo_positions", "mfe", "REAL NOT NULL DEFAULT 0"},
		{"demo_positions", "closed_lots", "REAL NOT NULL DEFAULT 0"},
		{"demo_positions", "closed_sum", "REAL NOT NULL DEFAULT 0"},
		{"demo_positions", "realized", "REAL NOT NULL DEFAULT 0"},
		// What a lot of the position costs to deal, and whose costs the account
		// is charged (DemoAccount.Fees).
		{"demo_positions", "fee", "REAL NOT NULL DEFAULT 0"},
		// When an order or a position's levels last moved (DemoOrder.Changed).
		{"demo_positions", "changed", "INTEGER NOT NULL DEFAULT 0"},
		{"demo_orders", "changed", "INTEGER NOT NULL DEFAULT 0"},
		// Which of the owner's demos they belong to (demos).
		{"demo_positions", "demo_id", "INTEGER NOT NULL DEFAULT 0"},
		{"demo_orders", "demo_id", "INTEGER NOT NULL DEFAULT 0"},
		// The first stop a position was given: what was put at risk.
		{"demo_positions", "first_stop", "REAL NOT NULL DEFAULT 0"},
		// What moves the stop by itself (DemoPosition.Trail, EvenAt).
		{"demo_positions", "trail", "REAL NOT NULL DEFAULT 0"},
		{"demo_positions", "even_at", "REAL NOT NULL DEFAULT 0"},
		// What a night takes from or gives to a lot of it, what the nights have made on
		// the lots closed so far, and the demos held on an account free of swap.
		{"demo_positions", "swap", "REAL NOT NULL DEFAULT 0"},
		{"demo_positions", "swapped", "REAL NOT NULL DEFAULT 0"},
		// When the last part of it was closed (DemoPosition.Parted).
		{"demo_positions", "parted", "INTEGER NOT NULL DEFAULT 0"},
		{"demos", "swap_free", "INTEGER NOT NULL DEFAULT 0"},
		// The passed demo one goes on from, how a funded one pays, and what its payouts
		// have taken and left behind (DemoAccount).
		{"demos", "after", "INTEGER NOT NULL DEFAULT 0"},
		{"demos", "payout", "TEXT NOT NULL DEFAULT ''"},
		{"demos", "taken", "REAL NOT NULL DEFAULT 0"},
		{"demos", "day_taken", "REAL NOT NULL DEFAULT 0"},
		{"demos", "floor_at", "REAL NOT NULL DEFAULT 0"},
		{"demo_accounts", "fees", "TEXT NOT NULL DEFAULT ''"},
		// The address a headline came from, which decides who sees it.
		{"news", "feed", "TEXT NOT NULL DEFAULT ''"},
		// A firm's day that turns at half past, a daily limit taken from the
		// day's own balance, and one that only stops the day.
		{"prop_profiles", "reset_minute", "INTEGER NOT NULL DEFAULT 0"},
		{"prop_profiles", "daily_of_day", "INTEGER NOT NULL DEFAULT 0"},
		{"prop_profiles", "daily_pauses", "INTEGER NOT NULL DEFAULT 0"},
		// The ready-made programme and its phase the rules came from.
		{"prop_profiles", "program", "TEXT NOT NULL DEFAULT ''"},
		{"prop_profiles", "phase", "TEXT NOT NULL DEFAULT ''"},
		// The timeframe whose candle has to close beyond an alert's level;
		// empty: the alert fires when the price touches it.
		{"alerts", "close_tf", "TEXT NOT NULL DEFAULT ''"},
		// The level a level alert follows (store.LevelKeys).
		{"alerts", "level_key", "TEXT NOT NULL DEFAULT ''"},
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
	return rebuildForOwner(db)
}

// onceMigrations change data rather than shape, and must run exactly once.
var onceMigrations = []struct {
	name  string
	stmts []string
	run   func(*sql.Tx) error // what SQL alone cannot do, after stmts
}{
	{
		// The one demo account each had becomes the first of their demos, with
		// the orders and positions that were in it.
		name: "demos",
		stmts: []string{
			`INSERT INTO demos (owner, name, currency, start_balance, balance, created, picked, fees, day_start, peak)
			 SELECT owner, 'Demo', currency, start_balance, balance, created, created, fees, balance, MAX(balance, start_balance) FROM demo_accounts
			 WHERE owner NOT IN (SELECT owner FROM demos)`,
			`UPDATE demo_positions SET demo_id=COALESCE((SELECT MIN(id) FROM demos d WHERE d.owner=demo_positions.owner), 0) WHERE demo_id=0`,
			`UPDATE demo_orders SET demo_id=COALESCE((SELECT MIN(id) FROM demos d WHERE d.owner=demo_orders.owner), 0) WHERE demo_id=0`,
		},
	},
	{
		// Demo trades journalled before the Journal sheet's columns existed:
		// their account, risk and K/Z are in the demo account's own rows.
		name: "demo-journal-columns",
		stmts: []string{
			`UPDATE journal_trades SET account='Demo' WHERE source='demo' AND account=''`,
			`UPDATE journal_trades SET pnl=(SELECT p.pnl FROM demo_positions p WHERE p.journal_id=journal_trades.id AND p.outcome<>'open')
			 WHERE source='demo' AND pnl IS NULL AND outcome<>'open'`,
			`UPDATE journal_trades SET risk_usd=(SELECT ROUND(ABS(p.entry-p.stop)*p.lots*p.contract*p.rate, 2) FROM demo_positions p WHERE p.journal_id=journal_trades.id AND p.stop>0)
			 WHERE source='demo' AND risk_usd IS NULL`,
		},
	},
	{
		// Yahoo daily and weekly bars cached before they followed the
		// exchange's clock: the same day stored twice, and bars an hour off
		// across a clock change. It is only cache, so it is dropped rather than
		// repaired; the next request downloads it again, correctly placed.
		name: "yahoo-session-bars",
		stmts: []string{
			`DELETE FROM candles WHERE provider='yahoo' AND interval IN ('1d','1w')`,
			`DELETE FROM candle_ranges WHERE provider='yahoo' AND interval IN ('1d','1w')`,
		},
	},
	{
		// Yahoo answers a window of a minute or two with no bars, and every
		// short top-up of an intraday series was recorded as downloaded anyway,
		// leaving holes nothing would refill. Forgetting what was covered makes
		// the next request download the window again; the bars themselves stay.
		name: "yahoo-intraday-holes",
		stmts: []string{
			`DELETE FROM candle_ranges WHERE provider='yahoo' AND interval IN ('1m','5m','15m','30m','1h')`,
		},
	},
	{
		// Yahoo's futures arrive late, and their newest minutes were recorded
		// as downloaded before Yahoo had published them: holes in the 1m bars
		// and intraday bars cut short, kept for good. The feed now waits out
		// the delay; forgetting what was covered refills what is still inside
		// Yahoo's window. The bars stay and are overwritten by the download.
		name: "yahoo-futures-delay",
		stmts: []string{
			`DELETE FROM candle_ranges WHERE provider='yahoo' AND symbol LIKE '%=F'
			 AND interval IN ('1m','5m','15m','30m','1h','4h')`,
		},
	},
	{
		// ChartGo's "rebuild" wrote the previous day's and week's highs and
		// lows and the Asian range into its drawing space as lines, one
		// snapshot of one moment. The key levels draw the same prices live on
		// every chart, so ChartGo showed each of them twice, the stored copy
		// going stale. The button is gone and so are the copies — only the
		// detector's own lines, which it named go:<symbol>:<kind>; anything a
		// person drew in ChartGo stays.
		name: "chartgo-levels-removed",
		stmts: []string{
			`DELETE FROM drawings WHERE space='go' AND tool='levelLine' AND id LIKE 'go:%'`,
		},
	},
	{
		// Headlines used to be visible to everyone and filed under the source's
		// name, which every account picks for itself. They are now filed under
		// the feed's address and shown only to accounts that follow it.
		//
		// A stored headline does not record its address, only the name, so it is
		// recovered from the sources: where a name points to exactly one address
		// across all accounts, that address is the feed. Where it points to more
		// than one, nothing says which feed a row came from, and it stays unfiled —
		// hidden from everyone, and unless starred gone at the next prune. Every
		// headline still
		// published is fetched again within minutes, under its address.
		//
		// Stars were one flag for everybody. Each account that exists keeps every
		// star it could see before, so nobody loses one, and can drop the ones
		// that were not theirs.
		name: "news-per-owner",
		stmts: []string{
			`CREATE INDEX IF NOT EXISTS news_feed_url ON news (feed, url)`,
			`UPDATE news SET feed = (SELECT MIN(url) FROM news_sources ns WHERE ns.name = news.source)
			 WHERE feed = ''
			   AND (SELECT COUNT(DISTINCT url) FROM news_sources ns WHERE ns.name = news.source) = 1`,
			`INSERT OR IGNORE INTO news_favorites (owner, news_id, created)
			 SELECT o.owner, n.id, CAST(strftime('%s','now') AS INTEGER) * 1000
			 FROM news n,
			      (SELECT owner FROM news_sources UNION SELECT 'user:' || id FROM users) o
			 WHERE n.favorite = 1`,
		},
	},
	{
		// Gold on the watchlist was PAXG, a token on Binance's spot market
		// shown as XAUUSD — 22 $ under spot gold (2026-12-04). XAUUSD is now
		// Binance's XAUUSDT perpetual, a dollar from spot; the old row reads
		// "PAXG". Each list's PAXG becomes XAUUSDT where it stood. A list that
		// already has XAUUSDT keeps its PAXG: there it was chosen. Alerts and
		// drawings stay on PAXG — set at PAXG's prices, moved they would fire
		// and sit 22 $ off.
		name: "gold-is-xauusdt",
		stmts: []string{
			`UPDATE watchlist SET symbol = 'binancef:XAUUSDT'
			 WHERE symbol = 'binance:PAXGUSDT'
			   AND owner NOT IN (SELECT owner FROM watchlist WHERE symbol = 'binancef:XAUUSDT')`,
		},
	},
	{
		// US500 and NAS100 on the watchlist were Yahoo's cash indices, which
		// stop at the bell. They are now Hyperliquid's perpetuals at the cash
		// level, around the clock and in real time; the cash rows read SPX and
		// NDX. Each list's cash index becomes the perpetual where it stood,
		// unless the list already has it. Alerts and drawings stay where they
		// were set.
		name: "indices-on-hyperliquid",
		stmts: []string{
			`UPDATE watchlist SET symbol = 'hl:SP500'
			 WHERE symbol = 'yahoo:^GSPC'
			   AND owner NOT IN (SELECT owner FROM watchlist WHERE symbol = 'hl:SP500')`,
			`UPDATE watchlist SET symbol = 'hl:XYZ100'
			 WHERE symbol = 'yahoo:^NDX'
			   AND owner NOT IN (SELECT owner FROM watchlist WHERE symbol = 'hl:XYZ100')`,
		},
	},
	{
		// FXStreet answers 403 to automated readers and has for at least a
		// month: its feed is switched off where it was on, and no longer
		// offered to new accounts. The row stays, so it can be turned back on
		// if they ever open it.
		name: "fxstreet-refuses",
		stmts: []string{
			`UPDATE news_sources SET enabled = 0 WHERE url = 'https://www.fxstreet.com/rss/news'`,
		},
	},
	{
		// drawings_symbol was (symbol, interval) in a new file and (owner,
		// symbol, interval) in one whose drawings were rebuilt, so which index a
		// file held depended on the release that created it. Every query on
		// drawings filters on owner first, which drawings_owner_symbol serves:
		// the first shape was never used and the second is a copy of it.
		name: "drawings-symbol-index",
		stmts: []string{
			`DROP INDEX IF EXISTS drawings_symbol`,
		},
	},
	{
		// A page of headlines asks for some feeds' newest rows. With only
		// (feed, url) to go by, SQLite read every row those feeds held and
		// sorted them all before the LIMIT, so a page cost as much as the
		// feeds' whole 60 days. By feed and time it reads about a sixth.
		name: "news-feed-published-index",
		stmts: []string{
			`CREATE INDEX IF NOT EXISTS news_feed_published ON news (feed, published DESC)`,
		},
	},
	{
		// The days before activity was kept, as far as the sign-in log knows
		// them: those someone signed in on (Turkey's day, as returns.go).
		name: "activity-from-sign-ins",
		stmts: []string{
			`INSERT OR IGNORE INTO activity (owner, day)
			 SELECT 'user:' || e.user_id, strftime('%Y-%m-%d', e.ts / 1000 + 10800, 'unixepoch')
			 FROM auth_events e JOIN users u ON u.id = e.user_id
			 WHERE e.kind IN ('login_ok', 'account_activated')`,
		},
	},
	{
		name: "gold-at-spot",
		run:  func(tx *sql.Tx) error { return goldAtSpot(tx, level.New(), time.Now()) },
	},
	{
		// The journal's lists began with one method's names, the killzones and
		// models of ICT, and begin with general ones now. Whoever has written in
		// the journal and never changed the lists keeps the ones their trades
		// were filed under.
		name: "journal-lists-kept",
		run:  keepJournalLists,
	},
	{
		// A demo and an account kept by hand could share a name, and so could one
		// free demo and the next: the Journal added their trades up into a balance
		// that was neither's. Each has a name of its own now (freeName, handAccount).
		name: "demo-names",
		stmts: []string{
			`UPDATE demo_positions SET parted=MAX(changed, entry_ts) WHERE realized<>0 AND parted=0`,
			`WITH nth AS (SELECT id, ROW_NUMBER() OVER (PARTITION BY owner, name ORDER BY id) AS n FROM demos)
			 UPDATE demos SET name=name || ' #' || (SELECT n FROM nth WHERE nth.id=demos.id) WHERE id IN (SELECT id FROM nth WHERE n>1)`,
			`UPDATE journal_trades SET account=(SELECT d.name FROM demo_positions p JOIN demos d ON d.id=p.demo_id WHERE p.journal_id=journal_trades.id)
			 WHERE source='demo' AND id IN (SELECT p.journal_id FROM demo_positions p JOIN demos d ON d.id=p.demo_id)`,
			`UPDATE journal_trades SET account=account || ' (Journal)'
			 WHERE source<>'demo' AND book='' AND EXISTS (SELECT 1 FROM demos d WHERE d.owner=journal_trades.owner AND d.name=journal_trades.account)`,
		},
	},
}

// keepJournalLists writes the first lists into the settings of every account that
// has a trade in its journal and no settings of its own. The rest of the settings
// still come from the defaults (internal/server/book.go).
func keepJournalLists(tx *sql.Tx) error {
	first, err := json.Marshal(map[string]any{"lists": map[string][]string{
		"session": {"Asya", "London KZ", "NY AM KZ", "Silver Bullet", "London Close", "NY PM", "Killzone dışı"},
		"setup":   {"MMXM Buy Model", "MMXM Sell Model", "Sweep + CHoCH + FVG", "Order Block retest", "Silver Bullet FVG", "Diğer"},
	}})
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT OR IGNORE INTO user_prefs (owner, key, value, updated)
		SELECT DISTINCT owner, 'book.settings', ?, ? FROM journal_trades`, string(first), time.Now().UnixMilli())
	return err
}

// runOnce applies each one-off migration not yet recorded, together with its
// marker in one transaction, so a failure leaves it to be tried again whole.
func runOnce(db *sql.DB) error {
	for _, m := range onceMigrations {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM migrations WHERE name=?`, m.name).Scan(&n); err != nil {
			tx.Rollback()
			return err
		}
		if n > 0 {
			tx.Rollback()
			continue
		}
		for _, q := range m.stmts {
			if _, err := tx.Exec(q); err != nil {
				tx.Rollback()
				return fmt.Errorf("%s: %w", m.name, err)
			}
		}
		if m.run != nil {
			if err := m.run(tx); err != nil {
				tx.Rollback()
				return fmt.Errorf("%s: %w", m.name, err)
			}
		}
		if _, err := tx.Exec(`INSERT INTO migrations (name, applied) VALUES (?,?)`,
			m.name, time.Now().UTC().UnixMilli()); err != nil {
			tx.Rollback()
			return fmt.Errorf("%s: %w", m.name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("%s: %w", m.name, err)
		}
	}
	return nil
}

// rebuildForOwner fixes the two tables whose uniqueness was defined without a
// person in mind: watchlist keyed on the symbol alone, so one account watching
// BTCUSDT stopped every other account from watching it, and prop_profiles with
// a globally unique name, so two people could not both keep an "FTMO 100k".
//
// SQLite cannot alter a primary key or drop a unique constraint in place, so
// each is rebuilt: new table, copy, drop, rename — inside one transaction, so a
// failure halfway leaves the original intact rather than a half-copied stub.
func rebuildForOwner(db *sql.DB) error {
	for _, r := range []struct{ table, create, columns string }{
		{
			table: "watchlist",
			create: `CREATE TABLE watchlist_owned (
				owner    TEXT NOT NULL DEFAULT '',
				symbol   TEXT NOT NULL,
				favorite INTEGER NOT NULL DEFAULT 0,
				rank     INTEGER NOT NULL DEFAULT 0,
				added    INTEGER NOT NULL,
				PRIMARY KEY (owner, symbol)
			)`,
			columns: "symbol, favorite, rank, added",
		},
		{
			table: "prop_profiles",
			create: `CREATE TABLE prop_profiles_owned (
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
			)`,
			columns: `id, name, firm, note, initial_balance, currency,
				profit_target_pct, daily_loss_pct, reset_hour, reset_zone, reset_minute, daily_of_day, daily_pauses,
				max_loss_pct, max_loss_mode, trail_stops_initial,
				min_trading_days, min_profitable_days, profitable_day_pct,
				best_day_share_pct, program, phase, created, updated`,
		},
	} {
		// The owner column is the marker: present means this table is already
		// in the new shape, whether it was created that way or rebuilt earlier.
		has, err := hasColumn(db, r.table, "owner")
		if err != nil {
			return err
		}
		if has {
			continue
		}
		tmp := r.table + "_owned"
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		stmts := []string{
			r.create,
			fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM %s", tmp, r.columns, r.columns, r.table),
			fmt.Sprintf("DROP TABLE %s", r.table),
			fmt.Sprintf("ALTER TABLE %s RENAME TO %s", tmp, r.table),
		}
		for _, q := range stmts {
			if _, err := tx.Exec(q); err != nil {
				tx.Rollback()
				return fmt.Errorf("%s yeniden kurulamadı: %w", r.table, err)
			}
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("%s yeniden kurulamadı: %w", r.table, err)
		}
	}
	if err := rebuildDrawings(db); err != nil {
		return err
	}
	return ownerIndexes(db)
}

// ownerIndexes creates the indexes that mention owner. They live here rather
// than in the schema because the schema runs first, against tables that may
// still be in the old shape: an index under a name that does not exist yet is
// not skipped by IF NOT EXISTS, so it would be attempted against a column the
// migration is about to add and fail the whole start-up.
func ownerIndexes(db *sql.DB) error {
	for _, q := range []string{
		"CREATE INDEX IF NOT EXISTS trades_owner_ts ON trades (owner, symbol, ts)",
		"CREATE INDEX IF NOT EXISTS drawings_owner_symbol ON drawings (owner, symbol, interval)",
		"CREATE INDEX IF NOT EXISTS journal_owner_entry ON journal_trades (owner, entry_ts DESC)",
		"CREATE INDEX IF NOT EXISTS snapshots_owner_created ON snapshots (owner, created DESC)",
	} {
		if _, err := db.Exec(q); err != nil {
			return fmt.Errorf("index: %w", err)
		}
	}
	return nil
}

// rebuildDrawings re-keys drawings on (owner, id).
//
// Drawing ids are chosen by the browser, so two accounts can genuinely pick the
// same one. With a global key the second write hit the first row's id, was
// refused by the owner guard on the conflict clause, and returned success
// having saved nothing — the drawing simply disappeared, with no error to
// explain it. A composite key makes the two rows independent.
func rebuildDrawings(db *sql.DB) error {
	n, err := pkColumnCount(db, "drawings")
	if err != nil {
		return err
	}
	if n >= 2 {
		return nil
	}
	// The columns to carry across are read from the table itself rather than
	// listed here. The migration above runs first and adds columns with ALTER
	// TABLE; a fixed list would copy the old shape and silently drop everything
	// added since, on the same start-up that added it. That is not a rebuild
	// that fails loudly — the column simply is not there afterwards, and the
	// first query against it answers 500 long after the migration logged clean.
	have, err := columnNames(db, "drawings")
	if err != nil {
		return err
	}
	keep := make([]string, 0, len(have))
	for _, c := range []string{"id", "owner", "space", "symbol", "interval", "tool", "data", "updated"} {
		for _, h := range have {
			if h == c {
				keep = append(keep, c)
				break
			}
		}
	}
	cols := strings.Join(keep, ", ")

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	for _, q := range []string{
		`CREATE TABLE drawings_owned (
			id       TEXT NOT NULL,
			owner    TEXT NOT NULL DEFAULT '',
			space    TEXT NOT NULL DEFAULT '',
			symbol   TEXT NOT NULL,
			interval TEXT NOT NULL DEFAULT '',
			tool     TEXT NOT NULL,
			data     TEXT NOT NULL,
			updated  INTEGER NOT NULL,
			PRIMARY KEY (owner, id)
		)`,
		fmt.Sprintf("INSERT INTO drawings_owned (%s) SELECT %s FROM drawings", cols, cols),
		"DROP TABLE drawings",
		"ALTER TABLE drawings_owned RENAME TO drawings",
	} {
		if _, err := tx.Exec(q); err != nil {
			tx.Rollback()
			return fmt.Errorf("drawings yeniden kurulamadı: %w", err)
		}
	}
	return tx.Commit()
}

// ClaimUnowned hands every row written before accounts existed to owner. It is
// idempotent and cheap once done, so it can run on every start.
func (s *Store) ClaimUnowned(owner string) error {
	if owner == "" {
		return nil
	}
	for _, t := range ownedTables {
		if _, err := s.db.Exec(
			fmt.Sprintf("UPDATE %s SET owner=? WHERE owner=''", t), owner); err != nil {
			return fmt.Errorf("%s: %w", t, err)
		}
	}
	return nil
}

// pkColumnCount reports how many columns make up a table's primary key. It is
// how the drawings rebuild recognises the old single-column shape, since the
// owner column alone is no longer proof: an earlier migration added it there
// with ALTER TABLE, which cannot touch the key.
func pkColumnCount(db *sql.DB, table string) (int, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var cid int
		var name, ctype string
		var notNull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return 0, err
		}
		if pk > 0 {
			n++
		}
	}
	return n, rows.Err()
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

// columnNames lists a table's columns in declaration order.
func columnNames(db *sql.DB, table string) ([]string, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var cid int
		var name, ctype string
		var notNull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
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

// CandleAtOrBefore returns the newest cached candle starting at or before t.
func (s *Store) CandleAtOrBefore(provider, symbol string, iv market.Interval, t time.Time) (market.Candle, bool, error) {
	var ms int64
	var c market.Candle
	err := s.db.QueryRow(
		`SELECT ts,o,h,l,c,v FROM candles
		 WHERE provider=? AND symbol=? AND interval=? AND ts<=?
		 ORDER BY ts DESC LIMIT 1`,
		provider, symbol, string(iv), t.UnixMilli()).Scan(&ms, &c.Open, &c.High, &c.Low, &c.Close, &c.Volume)
	if err == sql.ErrNoRows {
		return market.Candle{}, false, nil
	}
	if err != nil {
		return market.Candle{}, false, err
	}
	c.Time = time.UnixMilli(ms).UTC()
	return c, true, nil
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
func (s *Store) AddTrade(owner string, t Trade) (int64, error) {
	if err := s.room("trades", "", owner, "", 1, MaxLedgerTrades, 0, 0, "işlem"); err != nil {
		return 0, err
	}
	res, err := s.db.Exec(
		`INSERT INTO trades (owner,ts,symbol,side,qty,price,fee,note) VALUES (?,?,?,?,?,?,?,?)`,
		owner, t.Time.UTC().UnixMilli(), t.Symbol, t.Side, t.Qty, t.Price, t.Fee, t.Note)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Trades returns the whole ledger, oldest first.
func (s *Store) Trades(owner string) ([]Trade, error) {
	rows, err := s.db.Query(`SELECT id,ts,symbol,side,qty,price,fee,note FROM trades WHERE owner=? ORDER BY ts, id`, owner)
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
func (s *Store) DeleteTrade(owner string, id int64) error {
	res, err := s.db.Exec(`DELETE FROM trades WHERE owner=? AND id=?`, owner, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("trade %d not found", id)
	}
	return nil
}
