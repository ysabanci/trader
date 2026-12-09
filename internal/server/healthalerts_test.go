package server

import (
	"testing"
	"time"

	"trader/internal/health"
)

func TestHealthAlertsOnlyOnChange(t *testing.T) {
	a := newHealthAlerts(10 * time.Minute)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	line := func(key, name string, st health.State, err string) health.Check {
		return health.Check{Key: key, Name: name, State: st, Err: err}
	}
	at := func(min int, checks ...health.Check) string {
		return a.step(now.Add(time.Duration(min)*time.Minute), checks)
	}

	if msg := at(0, line("backup", "Yerel yedek", health.OK, ""), line("news:A", "A", health.Warn, "429")); msg != "" {
		t.Fatalf("iyi ve uyarı: %q", msg)
	}
	// A failure is told once it has lasted the grace, and only once.
	if msg := at(1, line("backup", "Yerel yedek", health.Fail, "disk dolu")); msg != "" {
		t.Fatalf("hemen söylendi: %q", msg)
	}
	if msg := at(10, line("backup", "Yerel yedek", health.Fail, "disk dolu")); msg != "" {
		t.Fatalf("süre dolmadan: %q", msg)
	}
	if msg := at(11, line("backup", "Yerel yedek", health.Fail, "disk dolu")); msg != "Sistem:\n🔴 Yerel yedek — disk dolu" {
		t.Fatalf("10 dk sonra: %q", msg)
	}
	if msg := at(12, line("backup", "Yerel yedek", health.Fail, "başka hata")); msg != "" {
		t.Fatalf("ikinci kez söylendi: %q", msg)
	}
	// Recovery is told, with how long it lasted; a warning counts as recovered.
	if msg := at(71, line("backup", "Yerel yedek", health.Warn, "eski yedekler silinemedi")); msg != "Sistem:\n🟢 Yerel yedek düzeldi · 1 sa sürdü" {
		t.Fatalf("düzelme: %q", msg)
	}
	if msg := at(72, line("backup", "Yerel yedek", health.OK, "")); msg != "" {
		t.Fatalf("düzelme iki kez: %q", msg)
	}

	// A blip shorter than the grace says nothing, either way.
	at(80, line("stream:binance", "Binance spot akışı", health.Fail, "bağlantı kapandı"))
	if msg := at(82, line("stream:binance", "Binance spot akışı", health.OK, "")); msg != "" {
		t.Fatalf("kısa kopma: %q", msg)
	}

	// Two at once go in one message; a line that leaves the page is forgotten.
	at(100, line("offsite", "Dış yedek", health.Fail, "x"), line("telegram", "Telegram", health.Fail, "y"), line("news:B", "B", health.Fail, "z"))
	if msg := at(110, line("offsite", "Dış yedek", health.Fail, "x"), line("telegram", "Telegram", health.Fail, "y")); msg != "Sistem:\n🔴 Dış yedek — x\n🔴 Telegram — y" {
		t.Fatalf("iki birden: %q", msg)
	}
	if _, ok := a.since["news:B"]; ok {
		t.Fatal("sayfadan kalkan satır hatırlanıyor")
	}
}
