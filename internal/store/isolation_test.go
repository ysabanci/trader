package store

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"trader/internal/journal"
	"trader/internal/prop"
)

// These are the tests that make the accounts real. Everything else about
// multi-user support is plumbing; what actually has to hold is that one
// account cannot read, change or delete another's rows — and that the two are
// not silently sharing a key somewhere.

const (
	ali  = "ali@example.com"
	veli = "veli@example.com"
)

func isoStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "iso.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// TestTwoAccountsCanWatchTheSameSymbol is the constraint that used to make this
// impossible: the watchlist was keyed on the symbol alone.
func TestTwoAccountsCanWatchTheSameSymbol(t *testing.T) {
	st := isoStore(t)
	if err := st.AddWatch(ali, "binance:BTCUSDT"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddWatch(veli, "binance:BTCUSDT"); err != nil {
		t.Fatalf("ikinci hesap aynı sembolü izleyemedi: %v", err)
	}
	for _, who := range []string{ali, veli} {
		got, err := st.Watchlist(who)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Symbol != "binance:BTCUSDT" {
			t.Fatalf("%s: %+v", who, got)
		}
	}
}

func TestRemovingASymbolLeavesTheOtherAccountAlone(t *testing.T) {
	st := isoStore(t)
	st.AddWatch(ali, "binance:BTCUSDT")
	st.AddWatch(veli, "binance:BTCUSDT")

	if err := st.RemoveWatch(ali, "binance:BTCUSDT"); err != nil {
		t.Fatal(err)
	}
	got, err := st.Watchlist(veli)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("veli'nin sembolü de silinmiş: %+v", got)
	}
}

// TestAllWatchedSymbolsSpansEveryAccount is what keeps the collectors correct:
// they feed one shared quote hub, so they must subscribe to the union.
func TestAllWatchedSymbolsSpansEveryAccount(t *testing.T) {
	st := isoStore(t)
	st.AddWatch(ali, "binance:BTCUSDT")
	st.AddWatch(veli, "yahoo:EURUSD=X")
	st.AddWatch(veli, "binance:BTCUSDT") // followed by both, listed once

	got, err := st.AllWatchedSymbols()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("iki farklı sembol bekleniyordu: %v", got)
	}
}

func TestJournalIsPrivateToItsAccount(t *testing.T) {
	st := isoStore(t)
	tr := journal.Trade{
		Symbol: "binance:BTCUSDT", Side: "long",
		EntryTime: time.Now().UTC(), EntryPrice: 100, StopPrice: 90,
	}
	saved, err := st.SaveJournalTrade(ali, tr)
	if err != nil {
		t.Fatal(err)
	}

	if got, err := st.JournalTrades(veli, JournalQuery{}); err != nil || len(got) != 0 {
		t.Fatalf("veli ali'nin işlemlerini görüyor: %v %+v", err, got)
	}
	if _, err := st.JournalTrade(veli, saved.ID); err == nil {
		t.Fatal("veli ali'nin işlemini id ile okuyabildi")
	}
	if err := st.DeleteJournalTrade(veli, saved.ID); err == nil {
		t.Fatal("veli ali'nin işlemini silebildi")
	}
	// Still there for its owner.
	if got, err := st.JournalTrades(ali, JournalQuery{}); err != nil || len(got) != 1 {
		t.Fatalf("ali kendi işlemini kaybetti: %v %+v", err, got)
	}
}

// TestUpdatingAnotherAccountsTradeDoesNothing covers the write path: a guessed
// id must not be enough to overwrite somebody else's row.
func TestUpdatingAnotherAccountsTradeDoesNothing(t *testing.T) {
	st := isoStore(t)
	saved, err := st.SaveJournalTrade(ali, journal.Trade{
		Symbol: "binance:BTCUSDT", Side: "long",
		EntryTime: time.Now().UTC(), EntryPrice: 100, StopPrice: 90,
	})
	if err != nil {
		t.Fatal(err)
	}
	stolen := saved
	stolen.Note = "veli buradaydı"
	if _, err := st.SaveJournalTrade(veli, stolen); err == nil {
		t.Fatal("veli ali'nin işlemini güncelleyebildi")
	}
	back, err := st.JournalTrade(ali, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if back.Note != "" {
		t.Fatalf("not değiştirilmiş: %q", back.Note)
	}
}

func TestTwoAccountsCanKeepAProfileOfTheSameName(t *testing.T) {
	st := isoStore(t)
	p := prop.Profile{Name: "FTMO 100k", InitialBalance: 100000, MaxLossPct: 10}
	if _, err := st.SaveProp(ali, p); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveProp(veli, p); err != nil {
		t.Fatalf("aynı isim ikinci hesapta reddedildi: %v", err)
	}
	// And the name is still taken within one account.
	if _, err := st.SaveProp(ali, p); err == nil {
		t.Fatal("aynı hesapta mükerrer isim kabul edildi")
	}
	for _, who := range []string{ali, veli} {
		got, err := st.PropProfiles(who)
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: %v %+v", who, err, got)
		}
	}
}

func TestSnapshotsAndDrawingsArePrivate(t *testing.T) {
	st := isoStore(t)
	id, err := st.AddSnapshot(ali, Snapshot{Name: "kurulum", Symbol: "X", Interval: "1h"}, []byte("png"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := st.Snapshots(veli, ""); err != nil || len(got) != 0 {
		t.Fatalf("veli ali'nin kayıtlarını listeledi: %v %+v", err, got)
	}
	if _, err := st.Snapshot(veli, id); err == nil {
		t.Fatal("veli ali'nin kaydını okudu")
	}
	if _, err := st.SnapshotImage(veli, id); err == nil {
		t.Fatal("veli ali'nin görüntüsünü okudu")
	}
	if err := st.DeleteSnapshot(veli, id); err == nil {
		t.Fatal("veli ali'nin kaydını sildi")
	}

	d := Drawing{ID: "d1", Symbol: "X", Interval: "1h", Tool: "trend", Data: json.RawMessage("{}")}
	if err := st.PutDrawing(ali, "", d); err != nil {
		t.Fatal(err)
	}
	if got, err := st.Drawings(veli, "", "X", "1h"); err != nil || len(got) != 0 {
		t.Fatalf("veli ali'nin çizimlerini gördü: %v %+v", err, got)
	}
	if err := st.DeleteDrawing(veli, "", "d1"); err == nil {
		t.Fatal("veli ali'nin çizimini sildi")
	}
	// A drawing id is chosen by the client, so a collision is entirely possible:
	// it must create veli's own row rather than overwrite ali's.
	d.Tool = "rectangle"
	if err := st.PutDrawing(veli, "", d); err != nil {
		t.Fatal(err)
	}
	mine, err := st.Drawings(ali, "", "X", "1h")
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) != 1 || mine[0].Tool != "trend" {
		t.Fatalf("ali'nin çizimi ezilmiş: %+v", mine)
	}
	// And veli's own copy has to exist. This half is the one that was broken:
	// the write returned success and stored nothing, so the drawing vanished
	// with no error to explain it.
	theirs, err := st.Drawings(veli, "", "X", "1h")
	if err != nil {
		t.Fatal(err)
	}
	if len(theirs) != 1 || theirs[0].Tool != "rectangle" {
		t.Fatalf("veli'nin çizimi sessizce kaybolmuş: %+v", theirs)
	}
}

/* ── news sources ───────────────────────────────────────────────────────── */

func TestNewsSourcesAreSeededOncePerAccount(t *testing.T) {
	st := isoStore(t)
	defs := []NewsSource{
		{Name: "A", URL: "https://a.example/feed", Category: "makro", Tier: "ajans", Enabled: true},
		{Name: "B", URL: "https://b.example/feed", Category: "kripto", Tier: "kripto", Enabled: true},
	}
	if err := st.SeedNewsSources(ali, defs); err != nil {
		t.Fatal(err)
	}
	got, err := st.NewsSourcesFor(ali)
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %+v", err, got)
	}
	if other, err := st.NewsSourcesFor(veli); err != nil || len(other) != 0 {
		t.Fatalf("veli tohumlanmadan kaynak aldı: %v %+v", err, other)
	}

	// Removing one and seeding again must not put it back: an account that
	// cleared a feed on purpose should not find it returned on the next visit.
	if err := st.RemoveNewsSource(ali, "A"); err != nil {
		t.Fatal(err)
	}
	if err := st.SeedNewsSources(ali, defs); err != nil {
		t.Fatal(err)
	}
	got, err = st.NewsSourcesFor(ali)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "B" {
		t.Fatalf("silinen kaynak geri gelmiş: %+v", got)
	}
}

func TestNewsSourceToggleSurvivesAndStaysPrivate(t *testing.T) {
	st := isoStore(t)
	src := NewsSource{Name: "A", URL: "https://a.example/feed", Enabled: true}
	if err := st.AddNewsSource(ali, src); err != nil {
		t.Fatal(err)
	}
	if err := st.AddNewsSource(veli, src); err != nil {
		t.Fatalf("aynı kaynağı ikinci hesap ekleyemedi: %v", err)
	}
	if err := st.SetNewsSourceEnabled(ali, "A", false); err != nil {
		t.Fatal(err)
	}

	mine, _ := st.NewsSourcesFor(ali)
	if len(mine) != 1 || mine[0].Enabled {
		t.Fatalf("ali'nin kapatması yazılmamış: %+v", mine)
	}
	theirs, _ := st.NewsSourcesFor(veli)
	if len(theirs) != 1 || !theirs[0].Enabled {
		t.Fatalf("ali'nin kapatması veli'yi etkilemiş: %+v", theirs)
	}
	// The feed is still on for somebody, so the collector must keep polling it.
	all, err := st.AllEnabledNewsSources()
	if err != nil || len(all) != 1 {
		t.Fatalf("birleşim yanlış: %v %+v", err, all)
	}

	// Switched off by everyone, it drops out of the union entirely.
	if err := st.SetNewsSourceEnabled(veli, "A", false); err != nil {
		t.Fatal(err)
	}
	if all, err := st.AllEnabledNewsSources(); err != nil || len(all) != 0 {
		t.Fatalf("kimse açık tutmuyorken hâlâ çekiliyor: %v %+v", err, all)
	}
}

func TestRemovingASourceLeavesTheOtherAccountFollowing(t *testing.T) {
	st := isoStore(t)
	src := NewsSource{Name: "A", URL: "https://a.example/feed", Enabled: true}
	st.AddNewsSource(ali, src)
	st.AddNewsSource(veli, src)

	if err := st.RemoveNewsSource(ali, "A"); err != nil {
		t.Fatal(err)
	}
	theirs, err := st.NewsSourcesFor(veli)
	if err != nil || len(theirs) != 1 {
		t.Fatalf("veli'nin kaynağı da gitmiş: %v %+v", err, theirs)
	}
	if all, err := st.AllEnabledNewsSources(); err != nil || len(all) != 1 {
		t.Fatalf("veli hâlâ takip ederken çekilmiyor: %v %+v", err, all)
	}
}
