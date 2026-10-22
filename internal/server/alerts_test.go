package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

// TestAlertLifecycle: set, list, re-arm and delete a price alert over the API.
func TestAlertLifecycle(t *testing.T) {
	h := newServer(t)

	w, got := do(t, h, "POST", "/api/alerts",
		`{"symbol":"binance:BTCUSDT","kind":"price","price":80000,"cond":"up","note":"kırılım"}`)
	wantStatus(t, w, http.StatusOK)
	id := int64(got["id"].(float64))
	if got["active"] != true || got["mode"] != "once" {
		t.Fatalf("yeni alarm beklenen hâlde değil: %v", got)
	}

	w, got = do(t, h, "GET", "/api/alerts?symbol=binance:BTCUSDT", "")
	wantStatus(t, w, http.StatusOK)
	if list := got["alerts"].([]any); len(list) != 1 {
		t.Fatalf("listede %d alarm", len(list))
	}
	if got["telegram"] != false {
		t.Fatal("Telegram ayarı yokken açık görünüyor")
	}

	target := "/api/alerts?id=" + strconv.FormatInt(id, 10)
	w, got = do(t, h, "PATCH", target, `{"active":false,"mode":"every"}`)
	wantStatus(t, w, http.StatusOK)
	if got["active"] != false || got["mode"] != "every" {
		t.Fatalf("güncelleme uygulanmadı: %v", got)
	}

	w, _ = do(t, h, "DELETE", target, "")
	wantStatus(t, w, http.StatusNoContent)
	w, _ = do(t, h, "DELETE", target, "")
	wantStatus(t, w, http.StatusNotFound)
}

// TestAlertRejectsNonsense: an alert the engine could never meet is refused
// up front rather than stored and silently ignored.
func TestAlertRejectsNonsense(t *testing.T) {
	h := newServer(t)
	for _, body := range []string{
		`{"symbol":"X","kind":"price","price":0,"cond":"up"}`,
		`{"symbol":"X","kind":"price","price":10,"cond":"sideways"}`,
		`{"symbol":"","kind":"price","price":10,"cond":"up"}`,
		`{"symbol":"X","kind":"teleport"}`,
		`{"symbol":"X","kind":"price","price":10,"cond":"up","expires":"2000-01-01T00:00:00Z"}`,
	} {
		w, _ := do(t, h, "POST", "/api/alerts", body)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s kabul edildi: HTTP %d", body, w.Code)
		}
	}
}

// TestDrawingAlertMovesWithTheDrawingAndDiesWithIt: the alert's level comes
// from the stored drawing, is updated when the drawing is dragged, and goes
// when the drawing is deleted.
func TestDrawingAlertMovesWithTheDrawingAndDiesWithIt(t *testing.T) {
	h := newServer(t)
	put := func(price float64) {
		t.Helper()
		data, _ := json.Marshal(map[string]any{"points": []map[string]any{{"time": 1700000000, "price": price}}})
		body, _ := json.Marshal(map[string]any{"id": "seviye-1", "symbol": "yahoo:EURUSD=X", "interval": "1h", "tool": "horizontal", "data": string(data)})
		w, _ := do(t, h, "PUT", "/api/drawings?space=", string(body))
		wantStatus(t, w, http.StatusOK)
	}
	put(1.1200)

	w, got := do(t, h, "POST", "/api/alerts", `{"drawingId":"seviye-1","cond":"cross"}`)
	wantStatus(t, w, http.StatusOK)
	if got["kind"] != "price" || got["price"] != 1.12 || got["symbol"] != "yahoo:EURUSD=X" || got["tool"] != "horizontal" {
		t.Fatalf("alarm çizimden okunmadı: %v", got)
	}

	put(1.1300) // dragged
	_, got = do(t, h, "GET", "/api/alerts", "")
	a := got["alerts"].([]any)[0].(map[string]any)
	if a["price"] != 1.13 {
		t.Fatalf("çizim taşındı, alarm %v'de kaldı", a["price"])
	}

	w, _ = do(t, h, "DELETE", "/api/drawings?id=seviye-1&space=", "")
	wantStatus(t, w, http.StatusNoContent)
	_, got = do(t, h, "GET", "/api/alerts", "")
	if n := len(got["alerts"].([]any)); n != 0 {
		t.Fatalf("çizim silindi, %d alarm kaldı", n)
	}

	// A drawing that cannot carry an alert says so.
	data, _ := json.Marshal(map[string]any{"points": []map[string]any{{"time": 1, "price": 1}, {"time": 2, "price": 2}}})
	body, _ := json.Marshal(map[string]any{"id": "fib-1", "symbol": "X", "interval": "1h", "tool": "fibRetracement", "data": string(data)})
	do(t, h, "PUT", "/api/drawings?space=", string(body))
	w, _ = do(t, h, "POST", "/api/alerts", `{"drawingId":"fib-1","cond":"cross"}`)
	wantStatus(t, w, http.StatusBadRequest)
}
