package server

import (
	"fmt"
	"math"
	"net/http"
	"testing"
	"time"

	"trader/internal/demo"
)

// The demo account pays the commission of the prop account being tracked, of
// a firm chosen by hand, or nobody's.
func TestDemoCommission(t *testing.T) {
	h, e := demoServer(t)
	buy := func() (fee float64) {
		t.Helper()
		e.OnQuote("binance:BTCUSDT", demo.Quote{Bid: 100000, Ask: 100000, At: time.Now()})
		w, got := do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":0.5}`)
		wantStatus(t, w, http.StatusOK)
		id := int64(got["id"].(float64))
		if v, ok := got["fee"].(float64); ok {
			fee = v
		}
		w, _ = do(t, h, "POST", fmt.Sprintf("/api/demo/positions/%d/close", id), "")
		wantStatus(t, w, http.StatusOK)
		return fee
	}
	fees := func(body string, status int) map[string]any {
		t.Helper()
		w, got := do(t, h, "POST", "/api/demo/fees", body)
		wantStatus(t, w, status)
		return got
	}
	do(t, h, "GET", "/api/demo", "") // the account opens itself

	if fee := buy(); fee != 0 {
		t.Errorf("without a prop account a lot paid %v", fee)
	}
	// FTMO takes 0.065% of a coin's worth, there and back.
	track := func(firm, program, phase string) {
		t.Helper()
		w, got := do(t, h, "POST", "/api/prop/profiles", fmt.Sprintf(`{"name":"%s %s","firm":%q,"program":%q,"phase":%q,"initialBalance":100000,"currency":"USD","dailyLossPct":5,"maxLossPct":10,"maxLossMode":"static","resetZone":"UTC"}`, firm, phase, firm, program, phase))
		wantStatus(t, w, http.StatusOK)
		w, _ = do(t, h, "POST", "/api/prop/account", fmt.Sprintf(`{"profileId":%v,"balance":100000}`, got["id"]))
		wantStatus(t, w, http.StatusOK)
	}
	track("FTMO", "2-Step", "Faz 1")
	if fee := buy(); math.Abs(fee-65) > 1e-9 {
		t.Errorf("following FTMO a lot paid %v, want 65", fee)
	}
	_, view := do(t, h, "GET", "/api/demo", "")
	if f := view["fees"].(map[string]any); f["firm"] != "FTMO" || f["costs"] == nil || view["account"].(map[string]any)["balance"] != 100000-32.5 {
		t.Errorf("the account says %v with %v", f, view["account"])
	}
	// FunderPro takes it only once funded.
	track("FunderPro", "Classic", "Faz 1")
	_, view = do(t, h, "GET", "/api/demo", "")
	if f := view["fees"].(map[string]any); f["firm"] != "FunderPro" || f["free"] != true {
		t.Errorf("being tested at FunderPro: %v", f)
	}
	track("FunderPro", "Classic", "Fonlanmış")
	_, view = do(t, h, "GET", "/api/demo", "")
	if f := view["fees"].(map[string]any); f["free"] == true {
		t.Errorf("funded at FunderPro: %v", f)
	}

	// Another firm's, by hand; a programme with costs of its own keeps them.
	if got := fees(`{"fees":"FundedNext|Stellar Lite"}`, http.StatusOK); got["costs"].(map[string]any)["forex"].(map[string]any)["lot"] != 7.0 {
		t.Errorf("Stellar Lite: %v", got)
	}
	if fee := buy(); math.Abs(fee-40) > 1e-9 {
		t.Errorf("at FundedNext a lot paid %v, want 40", fee)
	}
	fees(`{"fees":"none"}`, http.StatusOK)
	if fee := buy(); fee != 0 {
		t.Errorf("free of commission a lot paid %v", fee)
	}
	fees(`{"fees":"Yok Böyle Firma|x"}`, http.StatusBadRequest)
	// A fresh start keeps the choice.
	w, _ := do(t, h, "POST", "/api/demo/reset", `{"balance":50000}`)
	wantStatus(t, w, http.StatusOK)
	if _, view = do(t, h, "GET", "/api/demo", ""); view["account"].(map[string]any)["fees"] != "none" {
		t.Errorf("after a reset: %v", view["account"])
	}
}
