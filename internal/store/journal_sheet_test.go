package store

import (
	"testing"
	"time"

	"trader/internal/journal"
)

// TestJournalSheetColumnsRoundTrip: the Journal sheet's columns are stored and
// read back, and a missing K/Z stays missing rather than turning into a zero.
func TestJournalSheetColumnsRoundTrip(t *testing.T) {
	st := open(t)
	pnl, risk := 9.4, 10.0
	at := time.Date(2026, 10, 14, 15, 5, 0, 0, time.UTC)
	saved, err := st.SaveJournalTrade("user:1", journal.Trade{
		Symbol: "XAUUSD", Side: "short", EntryTime: at, EntryPrice: 3718.5, StopPrice: 3723.5, TargetPrice: 3708.5,
		ExitTime: at, ExitPrice: 3713.5, Outcome: journal.OutcomeManual, Lots: 0.02,
		Account: "Challenge Faz 1", SessionTag: "NY AM KZ", Bias: "Bearish", Overnight: "Hayır", RulesOK: "Evet",
		Emotion: "Sakin", Lesson: "TP'ye gelmeden erken kapattım", Shot: "https://www.tradingview.com/x/abc/",
		MFEPrice: 3709, PnL: &pnl, RiskUSD: &risk, Setup: "Sweep + CHoCH + FVG",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.JournalTrade("user:1", saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Account != "Challenge Faz 1" || got.SessionTag != "NY AM KZ" || got.Bias != "Bearish" || got.Overnight != "Hayır" ||
		got.RulesOK != "Evet" || got.Emotion != "Sakin" || got.Lesson == "" || got.Shot == "" || got.MFEPrice != 3709 ||
		got.PnL == nil || *got.PnL != 9.4 || got.RiskUSD == nil || *got.RiskUSD != 10 {
		t.Fatalf("okunan: %+v", got)
	}

	got.PnL, got.RiskUSD = nil, nil
	if _, err := st.SaveJournalTrade("user:1", got); err != nil {
		t.Fatal(err)
	}
	again, _ := st.JournalTrade("user:1", saved.ID)
	if again.PnL != nil || again.RiskUSD != nil {
		t.Fatalf("boş K/Z sıfır olarak döndü: %v %v", again.PnL, again.RiskUSD)
	}

	bad := got
	bad.ID, bad.Shot = 0, "javascript:alert(1)"
	if _, err := st.SaveJournalTrade("user:1", bad); err == nil {
		t.Fatal("http olmayan ekran görüntüsü bağlantısı kabul edildi")
	}
}
