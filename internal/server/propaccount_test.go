package server

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func iso(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func TestPropAccountTracksTheJournal(t *testing.T) {
	h := newServer(t)

	w, got := do(t, h, "GET", "/api/prop/account", "")
	wantStatus(t, w, http.StatusOK)
	if got["account"] != nil {
		t.Fatalf("hesap kurulmadan dolu: %v", got)
	}

	w, prof := do(t, h, "POST", "/api/prop/profiles",
		`{"name":"FTMO 100k","firm":"FTMO","initialBalance":100000,"currency":"USD","profitTargetPct":10,
		  "dailyLossPct":5,"resetHour":0,"resetZone":"Europe/Prague","maxLossPct":10,"maxLossMode":"static"}`)
	wantStatus(t, w, http.StatusOK)
	pid := int64(prof["id"].(float64))

	w, _ = do(t, h, "POST", "/api/prop/account", fmt.Sprintf(`{"profileId":%d,"balance":0}`, pid))
	wantStatus(t, w, http.StatusBadRequest)
	w, _ = do(t, h, "POST", "/api/prop/account", `{"profileId":999999,"balance":100000}`)
	wantStatus(t, w, http.StatusBadRequest)

	w, got = do(t, h, "POST", "/api/prop/account", fmt.Sprintf(`{"profileId":%d,"balance":101000}`, pid))
	wantStatus(t, w, http.StatusOK)
	st := got["standing"].(map[string]any)
	if st["balance"] != 101000.0 || st["dayStart"] != 101000.0 || st["dailyFloor"] != 96000.0 || st["maxFloor"] != 90000.0 {
		t.Fatalf("ilk durum: %v", st)
	}

	time.Sleep(5 * time.Millisecond)
	now := time.Now()
	trade := func(body string) {
		t.Helper()
		w, _ := do(t, h, "POST", "/api/journal", body)
		wantStatus(t, w, http.StatusOK)
	}
	// Closed live, after the anchor: 1,200 points against × 0.5 lot = −600.
	trade(fmt.Sprintf(`{"symbol":"binance:BTCUSDT","side":"long","entryTime":%q,"entryPrice":80000,"stopPrice":79000,
		"exitTime":%q,"exitPrice":78800,"outcome":"stop","lots":0.5}`, iso(now.Add(-time.Hour)), iso(now)))
	// Open live with a stop: priced on the page, its stop cost reported.
	trade(fmt.Sprintf(`{"symbol":"binance:ETHUSDT","side":"short","entryTime":%q,"entryPrice":4000,"stopPrice":4050,"lots":2}`,
		iso(now.Add(-10*time.Minute))))
	// Live but unsized: counted, not valued.
	trade(fmt.Sprintf(`{"symbol":"binance:BTCUSDT","side":"long","entryTime":%q,"entryPrice":80000,"stopPrice":79000}`,
		iso(now.Add(-5*time.Minute))))
	// Replay: entered on a bar from a month ago, recorded now. Not exposure.
	trade(fmt.Sprintf(`{"symbol":"binance:BTCUSDT","side":"long","entryTime":%q,"entryPrice":60000,"stopPrice":59000,"lots":3}`,
		iso(now.Add(-30*24*time.Hour))))
	trade(fmt.Sprintf(`{"symbol":"binance:BTCUSDT","side":"long","entryTime":%q,"entryPrice":60000,"stopPrice":59000,
		"exitTime":%q,"exitPrice":62000,"outcome":"target","lots":3}`, iso(now.Add(-30*24*time.Hour)), iso(now.Add(-29*24*time.Hour))))

	w, got = do(t, h, "GET", "/api/prop/account", "")
	wantStatus(t, w, http.StatusOK)
	st = got["standing"].(map[string]any)
	if st["balance"] != 100400.0 || st["booked"] != 1.0 || st["sinceAnchor"] != -600.0 {
		t.Fatalf("bakiye günlükten: %v", st)
	}
	// The day opened before the loss: its floor does not move with it.
	if st["dayStart"] != 101000.0 || st["dailyFloor"] != 96000.0 {
		t.Fatalf("gün başı kaydı: %v", st)
	}
	pos := got["positions"].([]any)
	if len(pos) != 1 {
		t.Fatalf("yalnız canlı açık ETH pozisyonu beklendi: %v", pos)
	}
	p0 := pos[0].(map[string]any)
	if p0["symbol"] != "binance:ETHUSDT" || p0["rate"] != 1.0 || p0["contractSize"] != 1.0 || p0["stopLoss"] != -100.0 {
		t.Fatalf("pozisyon: %v", p0)
	}
	if got["unsized"] != 1.0 {
		t.Fatalf("lotsuz canlı işlem sayılmadı: %v", got["unsized"])
	}
	if b := got["booked"].([]any); len(b) != 1 || b[0].(map[string]any)["pnl"] != -600.0 {
		t.Fatalf("sayılan işlemler: %v", b)
	}

	// The platform's balance typed again later the same day: it replaces what
	// the journal booked, and the day keeps its opening.
	w, got = do(t, h, "POST", "/api/prop/account", fmt.Sprintf(`{"profileId":%d,"balance":100350}`, pid))
	wantStatus(t, w, http.StatusOK)
	st = got["standing"].(map[string]any)
	if st["balance"] != 100350.0 || st["booked"] != 0.0 || st["dayStart"] != 101000.0 {
		t.Fatalf("yeni çapa: %v", st)
	}

	w, _ = do(t, h, "DELETE", "/api/prop/account", "")
	wantStatus(t, w, http.StatusNoContent)
	_, got = do(t, h, "GET", "/api/prop/account", "")
	if got["account"] != nil {
		t.Fatalf("silinen hesap duruyor: %v", got)
	}
}

func TestPropAccountWithDeletedProfile(t *testing.T) {
	h := newServer(t)
	_, prof := do(t, h, "POST", "/api/prop/profiles",
		`{"name":"x","initialBalance":100000,"dailyLossPct":5,"maxLossPct":10,"maxLossMode":"static","resetZone":"UTC"}`)
	pid := int64(prof["id"].(float64))
	w, _ := do(t, h, "POST", "/api/prop/account", fmt.Sprintf(`{"profileId":%d,"balance":100000}`, pid))
	wantStatus(t, w, http.StatusOK)
	w, _ = do(t, h, "DELETE", fmt.Sprintf("/api/prop/profiles/%d", pid), "")
	if w.Code >= 300 {
		t.Fatalf("profil silinemedi: %d", w.Code)
	}
	w, got := do(t, h, "GET", "/api/prop/account", "")
	wantStatus(t, w, http.StatusOK)
	if got["error"] == nil || got["standing"] != nil {
		t.Fatalf("silinmiş profil açıklanmadı: %v", got)
	}
}
