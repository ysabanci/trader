package store

import (
	"database/sql"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"trader/internal/journal"
	"trader/internal/prop"
)

// testdata/upgrade holds every schema master has ever created, oldest first:
// each file is `sqlite3 .dump` of an empty database opened by that commit's own
// store.Open (the commit's internal/ tree from git archive, plus a test that
// calls Open), with the migration timestamps zeroed. Commits that left the
// schema as it was are skipped. The first line of each file names its commit.
//
// A server that has run since any of those commits holds a file in that shape
// (or a later one), so these are the inputs migrate has to handle; a database
// created by today's code skips every migration and proves nothing about them.

// loadShape writes the fixture into a new database file and returns its path.
// extra runs after it, to add rows in that release's own columns.
func loadShape(t *testing.T, fixture string, extra ...string) string {
	t.Helper()
	dump, err := os.ReadFile(filepath.Join("testdata", "upgrade", fixture))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range append([]string{string(dump)}, extra...) {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s yüklenemedi: %v", fixture, err)
		}
	}
	return path
}

// shapeOf describes every table as sorted lines: each column with its type,
// NOT NULL, default and place in the primary key, and each index with its
// columns. Column order is left out on purpose: ALTER TABLE appends, so an
// upgraded table lists its columns in a different order from a new one, and
// every query here names its columns. Collations and partial-index conditions
// are not compared.
func shapeOf(t *testing.T, db *sql.DB) []string {
	t.Helper()
	var tables []string
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}

	var out []string
	for _, tbl := range tables {
		out = append(out, "table "+tbl)
		cols, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", tbl))
		if err != nil {
			t.Fatal(err)
		}
		for cols.Next() {
			var cid, notNull, pk int
			var name, ctype string
			var dflt sql.NullString
			if err := cols.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
				t.Fatal(err)
			}
			d := "NULL"
			if dflt.Valid {
				d = dflt.String
			}
			out = append(out, fmt.Sprintf("column %s.%s %s notnull=%d default=%s pk=%d",
				tbl, name, strings.ToUpper(ctype), notNull, d, pk))
		}
		if err := cols.Close(); err != nil {
			t.Fatal(err)
		}

		type index struct {
			name, origin    string
			unique, partial int
		}
		var idx []index
		il, err := db.Query(fmt.Sprintf("PRAGMA index_list(%s)", tbl))
		if err != nil {
			t.Fatal(err)
		}
		for il.Next() {
			var seq int
			var x index
			if err := il.Scan(&seq, &x.name, &x.unique, &x.origin, &x.partial); err != nil {
				t.Fatal(err)
			}
			idx = append(idx, x)
		}
		if err := il.Close(); err != nil {
			t.Fatal(err)
		}
		for _, x := range idx {
			ii, err := db.Query(fmt.Sprintf("PRAGMA index_info(%s)", x.name))
			if err != nil {
				t.Fatal(err)
			}
			var on []string
			for ii.Next() {
				var seqno, cid int
				var col sql.NullString
				if err := ii.Scan(&seqno, &cid, &col); err != nil {
					t.Fatal(err)
				}
				on = append(on, col.String)
			}
			if err := ii.Close(); err != nil {
				t.Fatal(err)
			}
			// A constraint's index is named after the table it was declared
			// in, which a rebuild renames; only a created index keeps its name.
			name := x.name
			if x.origin != "c" {
				name = "(" + x.origin + ")"
			}
			out = append(out, fmt.Sprintf("index %s %s unique=%d partial=%d on (%s)",
				tbl, name, x.unique, x.partial, strings.Join(on, ", ")))
		}
	}
	sort.Strings(out)
	return out
}

// shapeDiff lists the lines only one side has.
func shapeDiff(want, got []string) (missing, extra []string) {
	in := func(list []string) map[string]bool {
		m := make(map[string]bool, len(list))
		for _, l := range list {
			m[l] = true
		}
		return m
	}
	w, g := in(want), in(got)
	for _, l := range want {
		if !g[l] {
			missing = append(missing, l)
		}
	}
	for _, l := range got {
		if !w[l] {
			extra = append(extra, l)
		}
	}
	return missing, extra
}

// TestUpgradeFromEveryPastShape opens each schema master has ever written and
// requires it to come out exactly like a new database: the same tables,
// columns, keys and indexes. Adding a field to a CREATE TABLE without a matching
// entry in migrate fails here, because CREATE TABLE IF NOT EXISTS leaves an
// existing table as it is; so does a rebuild that drops a column. A second
// start must change nothing, and every one-off migration must be marked done.
func TestUpgradeFromEveryPastShape(t *testing.T) {
	want := shapeOf(t, open(t).db)

	fixtures, err := filepath.Glob(filepath.Join("testdata", "upgrade", "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) < 20 {
		t.Fatalf("testdata/upgrade eksik: %d şema", len(fixtures))
	}
	for _, f := range fixtures {
		f := filepath.Base(f)
		t.Run(strings.TrimSuffix(f, ".sql"), func(t *testing.T) {
			path := loadShape(t, f)
			s, err := Open(path)
			if err != nil {
				t.Fatalf("eski şema açılamadı: %v", err)
			}
			missing, extra := shapeDiff(want, shapeOf(t, s.db))
			for _, l := range missing {
				t.Errorf("göçten sonra eksik: %s", l)
			}
			for _, l := range extra {
				t.Errorf("göçten sonra fazla: %s", l)
			}

			done := map[string]bool{}
			rows, err := s.db.Query(`SELECT name FROM migrations`)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var n string
				if err := rows.Scan(&n); err != nil {
					t.Fatal(err)
				}
				done[n] = true
			}
			rows.Close()
			for _, m := range onceMigrations {
				if !done[m.name] {
					t.Errorf("tek seferlik göç işaretlenmedi: %s", m.name)
				}
			}
			first := shapeOf(t, s.db)
			s.Close()

			s, err = Open(path)
			if err != nil {
				t.Fatalf("göçten sonra ikinci açılış: %v", err)
			}
			defer s.Close()
			if missing, extra := shapeDiff(first, shapeOf(t, s.db)); len(missing)+len(extra) > 0 {
				t.Errorf("ikinci açılış şemayı değiştirdi: -%v +%v", missing, extra)
			}
		})
	}
}

// TestUpgradeFromBeforeAccountsKeepsEveryRow starts from the last schema
// without accounts, when the watchlist was keyed on the symbol alone and a prop
// profile's name was unique across the whole file. The rebuild has to carry
// each row across, the owner claim has to hand them to the first account, and
// a second account must then be free to watch the same symbol and name a
// profile the same way, which is what the rebuild is for.
func TestUpgradeFromBeforeAccountsKeepsEveryRow(t *testing.T) {
	const sym = "binance:BTCUSDT"
	path := loadShape(t, "06-ca244ba.sql",
		`INSERT INTO watchlist (symbol, favorite, rank, added) VALUES ('binance:BTCUSDT', 1, 0, 1)`,
		`INSERT INTO prop_profiles (name, firm, initial_balance, created, updated) VALUES ('FTMO 100k', 'FTMO', 100000, 1, 1)`,
		`INSERT INTO drawings (id, symbol, interval, tool, data, updated) VALUES ('d1', 'binance:BTCUSDT', '15m', 'trend', '{}', 1)`,
		`INSERT INTO snapshots (name, symbol, interval, created) VALUES ('kurulum', 'binance:BTCUSDT', '15m', 1)`,
		`INSERT INTO journal_trades (symbol, side, entry_ts, entry_price, stop_price, created) VALUES ('binance:BTCUSDT', 'long', 1, 100, 90, 1)`,
		`INSERT INTO trades (ts, symbol, side, qty, price) VALUES (1, 'binance:BTCUSDT', 'buy', 1, 100)`,
	)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const first, second = "user:1", "user:2"
	if err := s.ClaimUnowned(first); err != nil {
		t.Fatal(err)
	}

	watch, err := s.Watchlist(first)
	if err != nil {
		t.Fatal(err)
	}
	if len(watch) != 1 || watch[0].Symbol != sym || !watch[0].Favorite {
		t.Errorf("izleme listesi taşınmadı: %+v", watch)
	}
	profiles, err := s.PropProfiles(first)
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 || profiles[0].Name != "FTMO 100k" || profiles[0].InitialBalance != 100000 {
		t.Errorf("prop profili taşınmadı: %+v", profiles)
	}
	drawings, err := s.Drawings(first, "", sym, "15m")
	if err != nil {
		t.Fatal(err)
	}
	if len(drawings) != 1 || drawings[0].ID != "d1" {
		t.Errorf("çizim taşınmadı: %+v", drawings)
	}
	snaps, err := s.Snapshots(first, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 1 || snaps[0].Name != "kurulum" {
		t.Errorf("anlık görüntü taşınmadı: %+v", snaps)
	}
	trades, err := s.JournalTrades(first, JournalQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(trades) != 1 || trades[0].Symbol != sym {
		t.Errorf("günlük işlemi taşınmadı: %+v", trades)
	}
	ledger, err := s.Trades(first)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger) != 1 || ledger[0].Price != 100 {
		t.Errorf("işlem defteri taşınmadı: %+v", ledger)
	}

	if err := s.AddWatch(second, sym); err != nil {
		t.Fatalf("ikinci hesap aynı sembolü izleyemedi: %v", err)
	}
	if w, err := s.Watchlist(second); err != nil || len(w) != 1 {
		t.Fatalf("ikinci hesabın listesi: %v %+v", err, w)
	}
	if _, err := s.SaveProp(second, prop.Profile{Name: "FTMO 100k", InitialBalance: 50000, DailyLossPct: 5}); err != nil {
		t.Fatalf("ikinci hesap aynı adla profil açamadı: %v", err)
	}
	if p, err := s.PropProfiles(first); err != nil || len(p) != 1 || p[0].InitialBalance != 100000 {
		t.Fatalf("ikinci hesabın profili ilkine dokundu: %v %+v", err, p)
	}
}

// TestUpgradeMakesOnlyTheFirstAccountsAdmins: the role column arrived with
// sign-up, and every account that existed before it was made by the operator,
// so each becomes admin. That has to happen once, when the column appears: run
// again, it would make every account that signed up since an admin.
func TestUpgradeMakesOnlyTheFirstAccountsAdmins(t *testing.T) {
	path := loadShape(t, "10-f43f590.sql",
		`INSERT INTO users (email, password, created, pw_changed) VALUES ('op@example.com', 'x', 1, 1)`)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	op, err := s.UserByEmail("op@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if op.Role != RoleAdmin {
		t.Fatalf("rol kolonundan önceki hesap admin olmadı: %q", op.Role)
	}
	if _, err := s.CreateUser("new@example.com", "x", base); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	nu, err := s.UserByEmail("new@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if nu.Role != RoleUser {
		t.Fatalf("sonradan açılan hesap yeniden açılışta %q oldu", nu.Role)
	}
}

// TestUpgradeLeavesSignedUpAccountsAlone starts from a schema that already has
// the role column: nobody there is promoted, whatever their role.
func TestUpgradeLeavesSignedUpAccountsAlone(t *testing.T) {
	path := loadShape(t, "11-ddaa448.sql",
		`INSERT INTO users (email, password, created, pw_changed, role) VALUES ('op@example.com', 'x', 1, 1, 'admin')`,
		`INSERT INTO users (email, password, created, pw_changed, username, role) VALUES ('u@example.com', 'x', 1, 1, 'uye', 'user')`)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for email, role := range map[string]string{"op@example.com": RoleAdmin, "u@example.com": RoleUser} {
		u, err := s.UserByEmail(email)
		if err != nil {
			t.Fatal(err)
		}
		if u.Role != role {
			t.Errorf("%s: rol %q, beklenen %q", email, u.Role, role)
		}
	}
}

// TestUpgradeFillsDemoTradesJournalColumns starts from the demo account's
// first schema, before the Journal sheet's columns. A closed demo trade there
// has its K/Z and risk only in the demo account's own row; the upgrade copies
// them into the journal and files the trade under the Demo account. A trade
// written by hand, and the K/Z of one still open, stay empty.
func TestUpgradeFillsDemoTradesJournalColumns(t *testing.T) {
	path := loadShape(t, "16-f538f4c.sql",
		// A closed demo trade: 2 lots of gold, 10 $ to the stop, 100 oz a lot.
		`INSERT INTO journal_trades (id, owner, symbol, side, entry_ts, entry_price, stop_price, exit_ts, exit_price, outcome, lots, source, created)
		 VALUES (1, 'user:1', 'binancef:XAUUSDT', 'long', 1, 2000, 1990, 2, 2020, 'win', 2, 'demo', 1)`,
		`INSERT INTO demo_positions (owner, symbol, side, lots, entry, entry_ts, stop, exit, exit_ts, outcome, pnl, contract, rate, journal_id)
		 VALUES ('user:1', 'binancef:XAUUSDT', 'long', 2, 2000, 1, 1990, 2020, 2, 'win', 3993, 100, 1, 1)`,
		// An open demo trade: its risk is known, its K/Z is not.
		`INSERT INTO journal_trades (id, owner, symbol, side, entry_ts, entry_price, stop_price, outcome, lots, source, created)
		 VALUES (2, 'user:1', 'binancef:XAUUSDT', 'short', 3, 2010, 2015, 'open', 1, 'demo', 3)`,
		`INSERT INTO demo_positions (owner, symbol, side, lots, entry, entry_ts, stop, outcome, contract, rate, journal_id)
		 VALUES ('user:1', 'binancef:XAUUSDT', 'short', 1, 2010, 3, 2015, 'open', 100, 1, 2)`,
		// Written by hand.
		`INSERT INTO journal_trades (id, owner, symbol, side, entry_ts, entry_price, stop_price, exit_ts, exit_price, outcome, created)
		 VALUES (3, 'user:1', 'binance:BTCUSDT', 'long', 4, 100, 90, 5, 120, 'win', 4)`,
	)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	trades, err := s.JournalTrades("user:1", JournalQuery{})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]journal.Trade{}
	for _, tr := range trades {
		byID[tr.ID] = tr
	}
	near := func(p *float64, want float64) bool { return p != nil && math.Abs(*p-want) < 1e-9 }

	closed := byID[1]
	if closed.Account != "Demo" || !near(closed.PnL, 3993) || !near(closed.RiskUSD, 2000) {
		t.Errorf("kapalı demo işlemi: hesap %q K/Z %v risk %v", closed.Account, closed.PnL, closed.RiskUSD)
	}
	live := byID[2]
	if live.Account != "Demo" || live.PnL != nil || !near(live.RiskUSD, 500) {
		t.Errorf("açık demo işlemi: hesap %q K/Z %v risk %v", live.Account, live.PnL, live.RiskUSD)
	}
	hand := byID[3]
	if hand.Account != "" || hand.PnL != nil || hand.RiskUSD != nil {
		t.Errorf("elle girilen işleme dokunuldu: hesap %q K/Z %v risk %v", hand.Account, hand.PnL, hand.RiskUSD)
	}
}
