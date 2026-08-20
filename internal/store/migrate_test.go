package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// legacyDrawings writes the drawings table as it stood before the composite key
// and before the space column: keyed on id alone, with neither owner nor space.
// A database in this shape is what a machine that has been running since before
// those changes actually holds, so it is the only input that exercises the
// rebuild path — a fresh database gets the current CREATE TABLE and skips it.
func legacyDrawings(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE drawings (
			id       TEXT NOT NULL PRIMARY KEY,
			symbol   TEXT NOT NULL,
			interval TEXT NOT NULL DEFAULT '',
			tool     TEXT NOT NULL,
			data     TEXT NOT NULL,
			updated  INTEGER NOT NULL
		)`,
		`INSERT INTO drawings (id, symbol, interval, tool, data, updated)
		 VALUES ('d1', 'binance:BTCUSDT', '15m', 'trend', '{}', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

// TestUpgradeFromLegacyDrawingsKeepsSpace guards the ordering trap in migrate:
// the column loop adds space with ALTER TABLE, and the rebuild that follows
// re-creates the table from an explicit column list. A column missing from that
// list is dropped again on the same start-up, and the failure is invisible
// until something queries it — the server answered 500 on every ChartGo read
// while reporting a clean migration.
func TestUpgradeFromLegacyDrawingsKeepsSpace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacyDrawings(t, path)

	s, err := Open(path)
	if err != nil {
		t.Fatalf("eski şemalı veritabanı açılamadı: %v", err)
	}
	defer s.Close()

	for _, col := range []string{"owner", "space"} {
		has, err := hasColumn(s.db, "drawings", col)
		if err != nil {
			t.Fatal(err)
		}
		if !has {
			t.Fatalf("göçten sonra drawings.%s kolonu yok", col)
		}
	}

	// The rebuild must carry the row across, not just the shape.
	var n int
	if err := s.db.QueryRow(
		`SELECT count(*) FROM drawings WHERE id='d1'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("eski çizim yeniden kurulumda kayboldu")
	}

	// And the row has to be reachable through the API the panel uses, with the
	// empty space that means "drawn by hand".
	got, err := s.Drawings("", "", "binance:BTCUSDT", "15m")
	if err != nil {
		t.Fatalf("Drawings okunamadı: %v", err)
	}
	if len(got) != 1 || got[0].ID != "d1" {
		t.Fatalf("elle çizilen alandan 1 çizim beklendi, %d geldi", len(got))
	}
}

// TestUpgradeFromRebuiltDrawingsWithoutSpace covers the state a machine is left
// in by the broken rebuild: the key is already composite, so the rebuild skips
// itself, and only the column loop can put space back. The live server sat in
// exactly this shape, so this is the path that has to heal it on restart.
func TestUpgradeFromRebuiltDrawingsWithoutSpace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "half.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE drawings (
			id       TEXT NOT NULL,
			owner    TEXT NOT NULL DEFAULT '',
			symbol   TEXT NOT NULL,
			interval TEXT NOT NULL DEFAULT '',
			tool     TEXT NOT NULL,
			data     TEXT NOT NULL,
			updated  INTEGER NOT NULL,
			PRIMARY KEY (owner, id)
		)`,
		`INSERT INTO drawings (id, owner, symbol, interval, tool, data, updated)
		 VALUES ('d1', '', 'binance:BTCUSDT', '15m', 'trend', '{}', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	has, err := hasColumn(s.db, "drawings", "space")
	if err != nil {
		t.Fatal(err)
	}
	if !has {
		t.Fatal("yarım kalmış şemada space kolonu geri gelmedi")
	}
	got, err := s.Drawings("", "", "binance:BTCUSDT", "15m")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("mevcut çizim kayboldu: %d", len(got))
	}
}

// TestUpgradeFromLegacyDrawingsSeparatesSpaces proves the rebuilt table still
// keys the way the space column exists to support: detector output and hand
// drawings share a symbol without either one appearing in the other's reads.
func TestUpgradeFromLegacyDrawingsSeparatesSpaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacyDrawings(t, path)

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.PutDrawing("", "go", Drawing{
		ID: "g1", Symbol: "binance:BTCUSDT", Interval: "15m", Tool: "levelLine", Data: []byte(`{}`),
	}); err != nil {
		t.Fatalf("makine alanına yazılamadı: %v", err)
	}

	hand, err := s.Drawings("", "", "binance:BTCUSDT", "15m")
	if err != nil {
		t.Fatal(err)
	}
	if len(hand) != 1 || hand[0].ID != "d1" {
		t.Fatalf("elle çizilen alan makine çıktısıyla kirlendi: %+v", hand)
	}

	machine, err := s.Drawings("", "go", "binance:BTCUSDT", "15m")
	if err != nil {
		t.Fatal(err)
	}
	if len(machine) != 1 || machine[0].ID != "g1" {
		t.Fatalf("makine alanından 1 çizim beklendi: %+v", machine)
	}
}
