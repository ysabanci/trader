package store

import (
	"path/filepath"
	"testing"
	"time"
)

// TestReadThenWriteSurvivesAnotherWriter: a transaction that reads before
// it writes (ResetDemo, the candle cache's range record) must not fail
// because another connection wrote in between. Begun deferred, it held a
// read snapshot that SQLite cannot turn into a write once the database has
// moved on, and answered "database is locked" at once, without waiting
// (seen in production on the cache, and on the demo reset in e2e).
func TestReadThenWriteSurvivesAnotherWriter(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "tx.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM demo_positions`).Scan(&n); err != nil {
		t.Fatal(err)
	}

	other := make(chan error, 1)
	go func() { other <- s.AddWatch("user:9", "binance:ETHUSDT") }()
	time.Sleep(200 * time.Millisecond) // the other writer has its chance first

	if _, err := tx.Exec(`DELETE FROM demo_orders WHERE owner = ?`, "user:9"); err != nil {
		t.Fatalf("okuyup yazan işlem başka bir yazar yüzünden düştü: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-other:
		if err != nil {
			t.Fatalf("öteki yazar düştü: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("öteki yazar işlem bitince de yazamadı")
	}
}
