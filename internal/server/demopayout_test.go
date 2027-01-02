package server

import (
	"fmt"
	"net/http"
	"testing"
)

// A passed test opens the funded account, once. What is taken out of it is paid by the
// firm's split, and is in every page's figures as money made and not as money lost.
func TestThePassedDemoIsFundedAndPays(t *testing.T) {
	h, e := demoServer(t)
	do(t, h, "GET", "/api/demo", "")
	// makes trades BTC from 75,000 to price, one way.
	makes := func(lots, price float64) {
		t.Helper()
		btcAt(e, 75000)
		w, p := do(t, h, "POST", "/api/demo/orders", fmt.Sprintf(`{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":%v}`, lots))
		wantStatus(t, w, http.StatusOK)
		btcAt(e, price)
		w, _ = do(t, h, "POST", fmt.Sprintf("/api/demo/positions/%v/close", p["id"]), "")
		wantStatus(t, w, http.StatusOK)
	}
	_, test := do(t, h, "POST", "/api/demo/start", `{"firm":"Breakout","program":"1-Step Turbo","size":5000}`)
	if test["name"] != "Breakout 1-Step Turbo 5K" {
		t.Fatalf("tek aşamalı denemenin adı: %v", test["name"])
	}
	do(t, h, "POST", "/api/demo/fees", `{"fees":"none"}`)
	makes(0.1, 80000) // +499
	_, v := do(t, h, "GET", "/api/demo", "")
	if v["books"].(map[string]any)["Breakout 1-Step Turbo 5K"].(map[string]any)["next"] != "Fonlanmış" || num(t, v, "passed") != 1 {
		t.Fatalf("geçen deneme: %v", v["books"])
	}
	w, a := do(t, h, "POST", "/api/demo/next", fmt.Sprintf(`{"id":%v}`, test["id"]))
	wantStatus(t, w, http.StatusOK)
	name := "Breakout 1-Step Turbo 5K · Fonlanmış"
	if a["name"] != name || num(t, a, "balance") != 5000 || a["price"] != nil || a["fees"] != "none" {
		t.Fatalf("fonlanmış hesap: %v", a)
	}
	w, _ = do(t, h, "POST", "/api/demo/next", fmt.Sprintf(`{"id":%v}`, test["id"]))
	wantStatus(t, w, http.StatusBadRequest)

	pay := func(amount float64) int {
		w, _ := do(t, h, "POST", "/api/demo/payout", fmt.Sprintf(`{"id":%v,"amount":%v}`, a["id"], amount))
		return w.Code
	}
	if pay(100) != http.StatusBadRequest {
		t.Fatal("kârsız hesaptan ödeme alındı")
	}
	makes(0.05, 80005) // (80000 − 75005) × 0.05 = 249.75
	_, v = do(t, h, "GET", "/api/demo", "")
	due := v["books"].(map[string]any)[name].(map[string]any)["pays"].(map[string]any)
	if num(t, due, "due", "most") != 249.75 || num(t, due, "due", "pays") != 199.8 || num(t, due, "rule", "sharePct") != 80 || num(t, due, "paid") != 0 {
		t.Fatalf("sıradaki ödeme: %v", due)
	}
	if num(t, v, "trial", "maxFloor") != 4850 || v["trial"].(map[string]any)["progress"].(map[string]any)["target"] != 0.0 {
		t.Fatalf("fonlanmış hesabın kuralları: %v", v["trial"])
	}
	if code := pay(200); code != http.StatusOK {
		t.Fatalf("ödeme: %d", code)
	}

	_, v = do(t, h, "GET", "/api/demo", "")
	due = v["books"].(map[string]any)[name].(map[string]any)["pays"].(map[string]any)
	if num(t, v, "account", "balance") != 5049.75 || num(t, v, "account", "taken") != 200 || num(t, due, "paid") != 160 || num(t, due, "taken") != 200 ||
		len(due["list"].([]any)) != 1 || num(t, due, "due", "nth") != 2 || num(t, v, "trial", "progress", "profit") != 249.75 || num(t, v, "trial", "today") != 249.75 {
		t.Fatalf("ödemeden sonra: %v %v %v", v["account"], due, v["trial"])
	}
	_, rows := doList(t, h, "GET", "/api/demo/trials")
	if len(rows) != 2 || num(t, rows[0], "pnl") != 249.75 || num(t, rows[0], "pays", "paid") != 160 || rows[1]["next"] != nil || rows[1]["pays"] != nil {
		t.Fatalf("denemeler: %v", rows)
	}
	_, book := doList(t, h, "GET", "/api/journal")
	made, taken := 0.0, 0.0
	for _, x := range book {
		if x["account"] == name {
			made += numOr(x["pnl"])
			taken += numOr(x["taken"])
			if x["gone"] == "payout" && x["pnl"] != nil {
				t.Fatalf("ödeme zarar sayıldı: %v", x)
			}
		}
	}
	if made != 249.75 || taken != 200 {
		t.Fatalf("Journal: %v kâr, %v çekilen", made, taken)
	}

	// Ended, it is no test that was failed, and keeps what it paid.
	btcAt(e, 75000)
	do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":0.05}`)
	btcAt(e, 70000)
	_, v = do(t, h, "GET", "/api/demo", "")
	due = v["books"].(map[string]any)[name].(map[string]any)["pays"].(map[string]any)
	if v["account"].(map[string]any)["state"] != "failed" || num(t, v, "failed") != 0 || num(t, due, "paid") != 160 || due["due"] != nil {
		t.Fatalf("kapanan fonlanmış hesap: %v, %v kaldı, %v", v["account"], v["failed"], due)
	}
	if w, _ := do(t, h, "DELETE", fmt.Sprintf("/api/demo/trials/%v", a["id"]), ""); w.Code != http.StatusNoContent {
		t.Fatalf("silme: %d", w.Code)
	}
	// Deleted, it can be opened anew.
	w, _ = do(t, h, "POST", "/api/demo/next", fmt.Sprintf(`{"id":%v}`, test["id"]))
	wantStatus(t, w, http.StatusOK)
}

func numOr(v any) float64 {
	f, _ := v.(float64)
	return f
}

// Rules typed by hand lead to a funded account as well, which keeps them, and ones with
// nothing to reach are for one already.
func TestHandTypedRulesAreFundedToo(t *testing.T) {
	h, e := demoServer(t)
	save := func(body string) float64 {
		t.Helper()
		w, p := do(t, h, "POST", "/api/prop/profiles", body)
		wantStatus(t, w, http.StatusOK)
		return num(t, p, "id")
	}
	id := save(`{"name":"Benimki","initialBalance":10000,"currency":"USD","profitTargetPct":5,"dailyLossPct":4,"maxLossPct":8,"maxLossMode":"static"}`)
	_, test := do(t, h, "POST", "/api/demo/start", fmt.Sprintf(`{"profile":%v}`, id))
	do(t, h, "POST", "/api/demo/fees", `{"fees":"none"}`)
	btcAt(e, 75000)
	_, p := do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":0.2}`)
	btcAt(e, 80000)
	do(t, h, "POST", fmt.Sprintf("/api/demo/positions/%v/close", p["id"]), "")
	w, a := do(t, h, "POST", "/api/demo/next", fmt.Sprintf(`{"id":%v}`, test["id"]))
	wantStatus(t, w, http.StatusOK)
	_, v := do(t, h, "GET", "/api/demo", "")
	pays := v["books"].(map[string]any)["Benimki · Fonlanmış"].(map[string]any)["pays"].(map[string]any)
	if a["name"] != "Benimki · Fonlanmış" || num(t, v, "trial", "dayFloor") != 9600 || num(t, v, "trial", "maxFloor") != 9200 ||
		num(t, pays, "rule", "sharePct") != 80 || pays["rule"].(map[string]any)["assumed"] != true {
		t.Fatalf("elle yazılan kuralların devamı: %v %v %v", a, v["trial"], pays)
	}

	id = save(`{"name":"Fonum","initialBalance":10000,"currency":"USD","dailyLossPct":4,"maxLossPct":8,"maxLossMode":"static"}`)
	do(t, h, "POST", "/api/demo/start", fmt.Sprintf(`{"profile":%v}`, id))
	_, v = do(t, h, "GET", "/api/demo", "")
	if v["books"].(map[string]any)["Fonum"].(map[string]any)["pays"] == nil {
		t.Fatalf("hedefsiz kurallar: %v", v["books"])
	}
}
