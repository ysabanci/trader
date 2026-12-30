package store

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"trader/internal/journal"
)

// Whoever has written in the journal keeps the lists it began with, once: not one
// who never did, and not over the lists somebody has saved.
func TestFirstJournalListsAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for _, own := range []string{"user:1", "user:1", "user:2"} {
		if _, err := st.SaveJournalTrade(own, journal.Trade{Symbol: "XAUUSD", Side: "long", EntryTime: at, EntryPrice: 4000, StopPrice: 3990}); err != nil {
			t.Fatal(err)
		}
	}
	type settings struct {
		StartBalance float64             `json:"startBalance"`
		Lists        map[string][]string `json:"lists"`
	}
	if err := st.SetPref("user:2", "book.settings", settings{StartBalance: 500, Lists: map[string][]string{"setup": {"Benim"}}}, at); err != nil {
		t.Fatal(err)
	}
	reopen := func() {
		st.Close()
		if st, err = Open(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.Exec(`DELETE FROM migrations WHERE name='journal-lists-kept'`); err != nil {
		t.Fatal(err)
	}
	reopen()
	defer func() { st.Close() }()

	// Read over defaults, as the server does: what is not a list stays theirs.
	one := settings{StartBalance: 10000, Lists: map[string][]string{"setup": {"Kırılım"}, "session": {"Londra"}, "tf": {"5m"}}}
	if err := st.Pref("user:1", "book.settings", &one); err != nil {
		t.Fatal(err)
	}
	if one.StartBalance != 10000 || one.Lists["tf"][0] != "5m" || len(one.Lists["setup"]) != 6 || one.Lists["setup"][0] != "MMXM Buy Model" ||
		strings.Join(one.Lists["session"], ",") != "Asya,London KZ,NY AM KZ,Silver Bullet,London Close,NY PM,Killzone dışı" {
		t.Errorf("yazanın listeleri: %+v", one)
	}
	var two settings
	if err := st.Pref("user:2", "book.settings", &two); err != nil || two.StartBalance != 500 || strings.Join(two.Lists["setup"], ",") != "Benim" {
		t.Errorf("kendi ayarı olanınki değişti: %+v %v", two, err)
	}
	if err := st.Pref("user:3", "book.settings", &two); err != ErrNoPref {
		t.Errorf("hiç yazmamışa ayar kondu: %v", err)
	}

	// An account that begins afterwards has the general ones, though it writes.
	if _, err := st.SaveJournalTrade("user:3", journal.Trade{Symbol: "XAUUSD", Side: "long", EntryTime: at, EntryPrice: 4000, StopPrice: 3990}); err != nil {
		t.Fatal(err)
	}
	reopen()
	if err := st.Pref("user:3", "book.settings", &two); err != ErrNoPref {
		t.Errorf("göç ikinci kez çalıştı: %v", err)
	}
}
