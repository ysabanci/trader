package server

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"trader/internal/demo"
	"trader/internal/prop"
)

const btc = "binance:BTCUSDT"

func btcAt(e *demo.Engine, mid float64) {
	e.OnQuote(btc, demo.Quote{Bid: mid - 5, Ask: mid + 5, At: time.Now()})
}

func num(t *testing.T, m map[string]any, keys ...string) float64 {
	t.Helper()
	var v any = m
	for _, k := range keys {
		next, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("%v içinde %q yok", keys, k)
		}
		v = next[k]
	}
	f, ok := v.(float64)
	if !ok {
		t.Fatalf("%v sayı değil: %v", keys, v)
	}
	return f
}

// An evaluation starts from a firm's programme, shows where it stands against
// the firm's limits, and is what the next order goes to.
func TestDemoStartsAsAnEvaluation(t *testing.T) {
	h, e := demoServer(t)
	do(t, h, "GET", "/api/demo", "")
	for _, bad := range []string{
		`{"firm":"Yok","program":"2-Step","size":100000}`, `{"firm":"FTMO","program":"2-Step","size":123}`,
		`{"firm":"FTMO","program":"2-Step","phase":"Faz 9","size":100000}`,
	} {
		w, _ := do(t, h, "POST", "/api/demo/start", bad)
		wantStatus(t, w, http.StatusBadRequest)
	}
	w, a := do(t, h, "POST", "/api/demo/start", `{"firm":"FTMO","program":"2-Step","size":100000}`)
	wantStatus(t, w, http.StatusOK)
	if a["name"] != "FTMO 2-Step 100K · Faz 1" || a["state"] != "open" || num(t, a, "price") <= 0 || a["priceCurrency"] == nil {
		t.Fatalf("başlayan demo: %v", a)
	}

	btcAt(e, 75000)
	w, _ = do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":2,"stop":74000}`)
	wantStatus(t, w, http.StatusOK)
	btcAt(e, 74500)
	_, v := do(t, h, "GET", "/api/demo", "")
	fee := num(t, v["positions"].([]any)[0].(map[string]any), "fee") * 2
	if num(t, v, "account", "id") != num(t, a, "id") || fee <= 0 || num(t, v, "equity") != round2(100000-1020-fee) {
		t.Fatalf("firmanın komisyonuyla net değer: %v, komisyon %v", v["equity"], fee)
	}
	if num(t, v, "trial", "dayFloor") != 95000 || num(t, v, "trial", "maxFloor") != 90000 || num(t, v, "trial", "progress", "target") != 10000 ||
		num(t, v, "trial", "progress", "tradingDays") != 1 {
		t.Fatalf("durumu: %v", v["trial"])
	}
	if demos := v["demos"].([]any); len(demos) != 2 || num(t, v, "starts", "Demo") != demoStart || num(t, v, "starts", "FTMO 2-Step 100K · Faz 1") != 100000 {
		t.Fatalf("demolar: %v, başlangıçlar: %v", demos, v["starts"])
	}

	// The other one is a pick away, with nothing of this one in it.
	free := num(t, v["demos"].([]any)[1].(map[string]any), "id")
	w, _ = do(t, h, "POST", "/api/demo/pick", fmt.Sprintf(`{"id":%v}`, free))
	wantStatus(t, w, http.StatusOK)
	_, v = do(t, h, "GET", "/api/demo", "")
	if num(t, v, "account", "id") != free || len(v["positions"].([]any)) != 0 || v["trial"] != nil || num(t, v, "equity") != demoStart {
		t.Fatalf("serbest demo: %v", v)
	}
	w, _ = do(t, h, "POST", "/api/demo/pick", `{"id":9999}`)
	wantStatus(t, w, http.StatusBadRequest)
	// It cannot be left with a position open.
	w, _ = do(t, h, "POST", "/api/demo/leave", fmt.Sprintf(`{"id":%v}`, a["id"]))
	wantStatus(t, w, http.StatusBadRequest)
}

// A failed evaluation takes no order and leaves its numbers behind; a passed
// one opens the next phase, which costs nothing more.
func TestDemoTrialsAndTheNextPhase(t *testing.T) {
	h, e := demoServer(t)
	do(t, h, "GET", "/api/demo", "")
	order := func(side string, lots float64, stop float64) map[string]any {
		t.Helper()
		w, got := do(t, h, "POST", "/api/demo/orders", fmt.Sprintf(`{"symbol":"binance:BTCUSDT","side":%q,"type":"market","lots":%v,"stop":%v}`, side, lots, stop))
		wantStatus(t, w, http.StatusOK)
		return got
	}
	btcAt(e, 75000)
	_, lost := do(t, h, "POST", "/api/demo/start", `{"firm":"FTMO","program":"2-Step","size":100000}`)
	order("long", 1, 74005) // 1,000 at risk: 1%
	btcAt(e, 73900)         // the stop
	btcAt(e, 75000)
	if _, v := do(t, h, "GET", "/api/demo", ""); num(t, v, "trial", "today") >= 0 || num(t, v, "trial", "today") != round2(num(t, v, "account", "balance")-100000) {
		t.Fatalf("bugün kapanan: %v, bakiye %v", v["trial"], v["account"])
	}
	order("long", 10, 0)
	btcAt(e, 74500) // −5,100 more
	w, _ := do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":1}`)
	wantStatus(t, w, http.StatusBadRequest)
	w, _ = do(t, h, "POST", "/api/demo/next", fmt.Sprintf(`{"id":%v}`, lost["id"]))
	wantStatus(t, w, http.StatusBadRequest)

	// One that asks for no trading days passes on its first profit.
	var firm, program, phase2 string
	for _, p := range prop.Presets() {
		if len(p.Phases) > 1 && p.Phases[0].MinTradingDays == 0 && p.Phases[0].MinProfitableDays == 0 && p.Rules.BestDaySharePct == 0 && p.Sizes[0].Fee > 0 {
			for _, s := range p.Sizes {
				if s.InitialBalance == 100000 {
					firm, program, phase2 = p.Firm, p.Program, p.Phases[1].Name
				}
			}
		}
	}
	if firm == "" {
		t.Skip("gün istemeyen program yok")
	}
	_, won := do(t, h, "POST", "/api/demo/start", fmt.Sprintf(`{"firm":%q,"program":%q,"size":100000}`, firm, program))
	btcAt(e, 75000)
	p := order("long", 2, 70000)
	btcAt(e, 85000)
	w, _ = do(t, h, "POST", fmt.Sprintf("/api/demo/positions/%v/close", p["id"]), "")
	wantStatus(t, w, http.StatusOK)
	_, v := do(t, h, "GET", "/api/demo", "")
	if v["account"].(map[string]any)["state"] != "passed" || v["books"].(map[string]any)[won["name"].(string)].(map[string]any)["next"] != phase2 {
		t.Fatalf("geçen demo: %v %v", v["account"], v["trial"])
	}
	w, next := do(t, h, "POST", "/api/demo/next", fmt.Sprintf(`{"id":%v}`, won["id"]))
	wantStatus(t, w, http.StatusOK)
	if next["rules"].(map[string]any)["phase"] != phase2 || num(t, next, "balance") != 100000 || next["price"] != nil {
		t.Fatalf("sıradaki aşama: %v", next)
	}

	if _, v = do(t, h, "GET", "/api/demo", ""); num(t, v, "passed") != 1 || num(t, v, "failed") != 1 {
		t.Fatalf("sayılar: %v geçti, %v kaldı", v["passed"], v["failed"])
	}

	r, rows := doList(t, h, "GET", "/api/demo/trials")
	wantStatus(t, r, http.StatusOK)
	if len(rows) != 3 || rows[0]["state"] != "open" || rows[1]["state"] != "passed" || rows[2]["state"] != "failed" {
		t.Fatalf("denemeler: %v", rows)
	}
	f := rows[2]
	if f["reason"] != "daily" || num(t, f, "trades") != 2 || num(t, f, "wins") != 0 || num(t, f, "noStop") != 1 || num(t, f, "worstDay") != 1 ||
		num(t, f, "riskPct") != 1 || num(t, f, "price") <= 0 || num(t, f, "loss", "pnl") >= -5000 || num(t, f, "dayLimit") != 5000 || num(t, f, "maxLimit") != 10000 || num(t, f, "target") != 10000 || len(f["curve"].([]any)) != 3 {
		t.Fatalf("kalan deneme: %v", f)
	}

	// The failed one can be deleted, and is gone from everywhere; the running one cannot.
	if w, _ := do(t, h, "DELETE", fmt.Sprintf("/api/demo/trials/%v", next["id"]), ""); w.Code != http.StatusBadRequest {
		t.Fatalf("süren deneme: %d", w.Code)
	}
	w, _ = do(t, h, "DELETE", fmt.Sprintf("/api/demo/trials/%v", f["id"]), "")
	wantStatus(t, w, http.StatusNoContent)
	if _, rows = doList(t, h, "GET", "/api/demo/trials"); len(rows) != 2 || rows[1]["state"] != "passed" {
		t.Fatalf("silmeden sonra: %v", rows)
	}
	if _, v = do(t, h, "GET", "/api/demo", ""); num(t, v, "passed") != 1 || num(t, v, "failed") != 0 {
		t.Fatalf("sayılar: %v geçti, %v kaldı", v["passed"], v["failed"])
	}
	_, book := doList(t, h, "GET", "/api/journal")
	for _, x := range book {
		if x["account"] == f["name"] {
			t.Fatalf("Journal'da kaldı: %v", x)
		}
	}
	if len(book) != 1 {
		t.Fatalf("Journal: %v", book)
	}
}

// A saved profile starts a demo with the rules as they were left, and is still
// the programme it came from: its price and its next phase.
func TestDemoFromASavedProfile(t *testing.T) {
	h, _ := demoServer(t)
	save := func(body string) float64 {
		t.Helper()
		w, p := do(t, h, "POST", "/api/prop/profiles", body)
		wantStatus(t, w, http.StatusOK)
		return num(t, p, "id")
	}
	mine := save(`{"name":"FTMO benimki","firm":"FTMO","program":"2-Step","phase":"Faz 1","initialBalance":100000,"currency":"USD","profitTargetPct":10,"dailyLossPct":3,"resetZone":"Europe/Prague","maxLossPct":10,"maxLossMode":"static"}`)
	w, a := do(t, h, "POST", "/api/demo/start", fmt.Sprintf(`{"profile":%v}`, mine))
	wantStatus(t, w, http.StatusOK)
	_, v := do(t, h, "GET", "/api/demo", "")
	if a["name"] != "FTMO 2-Step 100K · Faz 1" || num(t, a, "price") <= 0 || num(t, v, "trial", "dayFloor") != 97000 {
		t.Fatalf("profilden demo: %v %v", a, v["trial"])
	}
	typed := save(`{"name":"Kendi kurallarım","initialBalance":40000,"currency":"USD","dailyLossPct":5,"maxLossPct":10,"maxLossMode":"static"}`)
	if w, a = do(t, h, "POST", "/api/demo/start", fmt.Sprintf(`{"profile":%v}`, typed)); a["name"] != "Kendi kurallarım" || num(t, a, "balance") != 40000 || a["price"] != nil {
		t.Fatalf("elle yazılan kurallardan demo: %d %v", w.Code, a)
	}
	euro := save(`{"name":"Avro","initialBalance":40000,"currency":"EUR","dailyLossPct":5,"maxLossPct":10,"maxLossMode":"static"}`)
	for _, id := range []float64{euro, 999} {
		w, _ = do(t, h, "POST", "/api/demo/start", fmt.Sprintf(`{"profile":%v}`, id))
		wantStatus(t, w, http.StatusBadRequest)
	}
}

// Counting makes evaluations of the free demo's trades, and the Journal knows
// each by its name and its firm's limits.
func TestDemoCountsTheFreeOne(t *testing.T) {
	h, e := demoServer(t)
	do(t, h, "GET", "/api/demo", "")
	w, _ := do(t, h, "POST", "/api/demo/reset", `{"balance":5000}`)
	wantStatus(t, w, http.StatusOK)
	const turbo = `{"firm":"Breakout","program":"1-Step Turbo","size":5000}`
	w, _ = do(t, h, "POST", "/api/demo/count", turbo)
	wantStatus(t, w, http.StatusBadRequest) // nothing to count yet
	btcAt(e, 75000)
	do(t, h, "POST", "/api/demo/fees", `{"fees":"none"}`)
	_, p := do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":0.1}`)
	btcAt(e, 80000)
	w, _ = do(t, h, "POST", fmt.Sprintf("/api/demo/positions/%v/close", p["id"]), "")
	wantStatus(t, w, http.StatusOK)
	do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"short","type":"market","lots":0.01}`)
	_, v := do(t, h, "GET", "/api/demo", "")
	if num(t, v["demos"].([]any)[0].(map[string]any), "trades") != 2 {
		t.Fatalf("işlem sayısı: %v", v["demos"])
	}
	w, _ = do(t, h, "POST", "/api/demo/count", `{"firm":"Breakout","program":"1-Step Turbo","size":10000}`)
	wantStatus(t, w, http.StatusBadRequest)
	w, got := do(t, h, "POST", "/api/demo/count", turbo)
	wantStatus(t, w, http.StatusOK)
	if num(t, got, "passed") != 1 || num(t, got, "failed") != 0 || got["account"].(map[string]any)["name"] != "Breakout 1-Step Turbo 5K #2" {
		t.Fatalf("sayım: %v", got)
	}
	_, v = do(t, h, "GET", "/api/demo", "")
	if len(v["positions"].([]any)) != 1 || num(t, v, "account", "balance") != 5000 || num(t, v, "passed") != 1 ||
		num(t, v, "books", "Breakout 1-Step Turbo 5K", "target") != 450 || num(t, v, "books", "Breakout 1-Step Turbo 5K #2", "dayLimit") != 150 {
		t.Fatalf("sayımdan sonra: %v", v)
	}
}

// The free demo starts over by itself: the evaluation beside it goes on.
func TestResetLeavesTheEvaluationAlone(t *testing.T) {
	h, _ := demoServer(t)
	do(t, h, "GET", "/api/demo", "")
	_, a := do(t, h, "POST", "/api/demo/start", `{"firm":"FTMO","program":"2-Step","size":10000}`)
	w, free := do(t, h, "POST", "/api/demo/reset", `{"balance":25000}`)
	wantStatus(t, w, http.StatusOK)
	_, v := do(t, h, "GET", "/api/demo", "")
	demos := v["demos"].([]any)
	if num(t, v, "account", "id") != num(t, free, "id") || len(demos) != 2 || demos[1].(map[string]any)["id"] != a["id"] {
		t.Fatalf("demolar: %v", demos)
	}
	w, left := do(t, h, "POST", "/api/demo/leave", fmt.Sprintf(`{"id":%v}`, a["id"]))
	wantStatus(t, w, http.StatusOK)
	if left["state"] != "left" {
		t.Fatalf("bırakılan: %v", left)
	}
}
