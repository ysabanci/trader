package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"trader/internal/journal"
)

func isFull(err error) bool {
	var full *FullError
	return errors.As(err, &full)
}

// TestDrawingsHaveACeiling: past it a new drawing is refused, one already there
// can still be moved, another account is not affected, and deleting makes room.
func TestDrawingsHaveACeiling(t *testing.T) {
	s := open(t)
	draw := func(owner, id string, data string) error {
		return s.PutDrawing(owner, "", Drawing{ID: id, Symbol: "binance:BTCUSDT", Tool: "trend", Data: json.RawMessage(data)})
	}
	tx, _ := s.db.Begin()
	for i := range MaxDrawings {
		if _, err := tx.Exec(`INSERT INTO drawings (id, owner, space, symbol, interval, tool, data, updated) VALUES (?, 'u1', '', 'x', '', 'trend', '{}', 0)`, fmt.Sprint("d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := draw("u1", "yeni", "{}"); !isFull(err) {
		t.Fatalf("dolu hesaba çizim eklendi: %v", err)
	}
	if err := draw("u1", "d7", `{"points":[]}`); err != nil {
		t.Fatalf("var olan çizim taşınamadı: %v", err)
	}
	if err := draw("u2", "yeni", "{}"); err != nil {
		t.Fatalf("başka hesap etkilendi: %v", err)
	}
	if err := s.DeleteDrawing("u1", "", "d9"); err != nil {
		t.Fatal(err)
	}
	if err := draw("u1", "yeni", "{}"); err != nil {
		t.Fatalf("silince yer açılmadı: %v", err)
	}
	if err := draw("u2", "iri", `"`+strings.Repeat("a", MaxDrawingBytes)+`"`); !isFull(err) {
		t.Fatalf("boyut sınırı yok: %v", err)
	}
}

func TestSnapshotsHaveACeiling(t *testing.T) {
	s := open(t)
	snap := func(owner string, bytes int) error {
		_, err := s.AddSnapshot(owner, Snapshot{Name: "kayıt", Symbol: "x"}, make([]byte, bytes))
		return err
	}
	for range 5 {
		if err := snap("u1", MaxSnapshotBytes/5-100); err != nil {
			t.Fatal(err)
		}
	}
	if err := snap("u1", 1<<20); !isFull(err) {
		t.Fatalf("yer dolunca kayıt alındı: %v", err)
	}
	if err := snap("u2", 1<<20); err != nil {
		t.Fatalf("başka hesap etkilendi: %v", err)
	}
}

func TestJournalHasACeiling(t *testing.T) {
	s := open(t)
	if err := s.ImportJournalTrades("u1", make([]journal.Trade, MaxJournalTrades+1)); !isFull(err) {
		t.Fatalf("sınırı aşan içe aktarma alındı: %v", err)
	}
}
