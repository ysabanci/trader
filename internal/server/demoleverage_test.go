package server

import (
	"fmt"
	"net/http"
	"testing"
)

// A demo lends what the account it stands for does: nobody's, the instrument's usual; the
// prop account's or a chosen firm's; and one held to a firm's rules that firm's, whoever's
// commission it pays. The page is told how much, and what is tied up.
func TestDemoLeverage(t *testing.T) {
	h, e := demoServer(t)
	do(t, h, "GET", "/api/demo", "")
	btcAt(e, 75000) // one ties up 75,005 over the leverage
	order := func(lots float64) (int, string) {
		t.Helper()
		w, got := do(t, h, "POST", "/api/demo/orders", fmt.Sprintf(`{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":%v}`, lots))
		text, _ := got["error"].(string)
		return w.Code, text
	}
	lends := func(firm string, crypto float64) {
		t.Helper()
		_, v := do(t, h, "GET", "/api/demo", "")
		l, _ := v["fees"].(map[string]any)["leverage"].(map[string]any)
		if firm == "" {
			if l != nil {
				t.Fatalf("firması olmayan demonun kaldıracı: %v", l)
			}
			return
		}
		if l == nil || l["firm"] != firm || num(t, l, "of", "crypto") != crypto {
			t.Fatalf("%s, kripto %v bekleniyordu: %v", firm, crypto, l)
		}
	}
	refused := func(lots float64, want string) {
		t.Helper()
		if code, text := order(lots); code != http.StatusBadRequest || text != want {
			t.Fatalf("%v lot: %d %q", lots, code, text)
		}
	}

	lends("", 0)
	refused(14, "teminat yetmiyor: 14 lot 1:10 kaldıraçla 105,007 $ ister, boşta 100,000 $ var; en çok 13.33 lot açılabilir")

	w, prof := do(t, h, "POST", "/api/prop/profiles",
		`{"name":"FTMO 100k","firm":"FTMO","program":"2-Step","phase":"Faz 1","initialBalance":100000,"currency":"USD","dailyLossPct":5,"resetHour":0,"resetZone":"Europe/Prague","maxLossPct":10,"maxLossMode":"static"}`)
	wantStatus(t, w, http.StatusOK)
	w, _ = do(t, h, "POST", "/api/prop/account", fmt.Sprintf(`{"profileId":%v,"balance":100000}`, prof["id"]))
	wantStatus(t, w, http.StatusOK)
	lends("FTMO", 3.33)
	refused(5, "teminat yetmiyor: 5 lot 1:3.33 kaldıraçla 112,621 $ ister, boşta 100,000 $ var; en çok 4.43 lot açılabilir")

	w, fees := do(t, h, "POST", "/api/demo/fees", `{"fees":"Crypto Fund Trader|2 Phases"}`)
	wantStatus(t, w, http.StatusOK)
	if num(t, fees, "leverage", "of", "crypto") != 100 { // of an account as large as the demo
		t.Fatalf("seçilen firma: %v", fees)
	}
	if code, text := order(10); code != http.StatusOK {
		t.Fatalf("1:100 ile 10 lot: %s", text)
	}
	if _, v := do(t, h, "GET", "/api/demo", ""); num(t, v, "margin") != 7500.5 {
		t.Fatalf("teminat: %v", v["margin"])
	}

	w, _ = do(t, h, "POST", "/api/demo/start", `{"firm":"Breakout","program":"1-Step Turbo","size":5000}`)
	wantStatus(t, w, http.StatusOK)
	w, _ = do(t, h, "POST", "/api/demo/fees", `{"fees":"none"}`)
	wantStatus(t, w, http.StatusOK)
	lends("Breakout", 2)
	refused(1, "teminat yetmiyor: 1 lot 1:10 kaldıraçla 7,501 $ ister, boşta 5,000 $ var; en çok 0.66 lot açılabilir") // a bitcoin's own, not the coins'
}
