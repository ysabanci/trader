package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"trader/internal/feed"
	"trader/internal/market"
	"trader/internal/store"
)

// stubProvider serves a daily bar for every day in the window, so handler tests
// never touch the network.
type stubProvider struct {
	name string
	ivs  []market.Interval
	err  error
}

func (s *stubProvider) Name() string             { return s.name }
func (s *stubProvider) Supports(sym string) bool { return strings.HasSuffix(sym, "USDT") }
func (s *stubProvider) Intervals() []market.Interval {
	if s.ivs != nil {
		return s.ivs
	}
	return []market.Interval{market.Day1, market.Hour1}
}

func (s *stubProvider) Candles(_ context.Context, _ string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	if s.err != nil {
		return nil, s.err
	}
	var out []market.Candle
	step := iv.Duration()
	for t := start; t.Before(end); t = t.Add(step) {
		out = append(out, market.Candle{Time: t, Open: 100, High: 101, Low: 99, Close: 100.5, Volume: 1})
	}
	return out, nil
}

type catchAll struct{ stubProvider }

func (c *catchAll) Supports(string) bool { return true }

func newServer(t *testing.T, providers ...market.Provider) http.Handler {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if len(providers) == 0 {
		providers = []market.Provider{
			&stubProvider{name: "binance"},
			&catchAll{stubProvider{name: "yahoo", ivs: []market.Interval{market.Day1}}},
		}
	}
	var web fs.FS = fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>panel</h1>")}}
	srv := New(feed.New(market.NewRegistryWith(providers...), st), st, web, "127.0.0.1:8711")
	// The API tests run single-user; sign-in has its own tests (session_test.go).
	srv.SetSoleOwner("local")
	return srv.Handler()
}

func do(t *testing.T, h http.Handler, method, target string, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	// httptest defaults to example.com, which the Host guard rejects.
	r.Host = "127.0.0.1:8711"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var parsed map[string]any
	json.Unmarshal(w.Body.Bytes(), &parsed)
	return w, parsed
}

func wantStatus(t *testing.T, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("want HTTP %d, got %d: %s", code, w.Code, w.Body.String())
	}
}

/* ── basics ─────────────────────────────────────────────────────────── */

func TestHealthAndPanel(t *testing.T) {
	h := newServer(t)
	w, _ := do(t, h, "GET", "/api/health", "")
	wantStatus(t, w, http.StatusOK)

	w, _ = do(t, h, "GET", "/", "")
	wantStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "panel") {
		t.Fatal("the embedded panel must be served at /")
	}
}

func TestMetaListsIntervalsPerProvider(t *testing.T) {
	w, body := do(t, newServer(t), "GET", "/api/meta", "")
	wantStatus(t, w, http.StatusOK)

	provs, ok := body["providers"].([]any)
	if !ok || len(provs) != 2 {
		t.Fatalf("want two providers, got %v", body["providers"])
	}
	yahoo := provs[1].(map[string]any)
	ivs := yahoo["intervals"].([]any)
	for _, iv := range ivs {
		if iv == "4h" {
			t.Fatal("the fallback provider must not advertise 4h")
		}
	}
	if len(body["strategies"].([]any)) == 0 {
		t.Fatal("meta must list strategies")
	}
}

/* ── B6: the panel must be told which intervals a symbol supports ───── */

func TestResolveReportsProviderAndIntervals(t *testing.T) {
	h := newServer(t)
	w, body := do(t, h, "GET", "/api/resolve?symbol=BTCUSDT", "")
	wantStatus(t, w, http.StatusOK)
	if body["provider"] != "binance" || body["symbol"] != "binance:BTCUSDT" {
		t.Fatalf("bad resolution: %v", body)
	}

	w, body = do(t, h, "GET", "/api/resolve?symbol=EURUSD=X", "")
	wantStatus(t, w, http.StatusOK)
	if body["provider"] != "yahoo" {
		t.Fatalf("want yahoo, got %v", body["provider"])
	}
	if got := len(body["intervals"].([]any)); got != 1 {
		t.Fatalf("the fallback provider serves one interval here, got %d", got)
	}
}

func TestResolveNeedsASymbol(t *testing.T) {
	w, _ := do(t, newServer(t), "GET", "/api/resolve", "")
	wantStatus(t, w, http.StatusBadRequest)
}

/* ── B2 / B3: the window must be bounded, and refused loudly ────────── */

func TestRejectsAbsurdBarCount(t *testing.T) {
	w, body := do(t, newServer(t), "GET", "/api/candles?symbol=BTCUSDT&interval=1m&days=400", "")
	wantStatus(t, w, http.StatusBadRequest)
	if msg, _ := body["error"].(string); !strings.Contains(msg, "bar") {
		t.Fatalf("the error should explain the bar limit, got %q", msg)
	}
}

func TestRejectsAbsurdDays(t *testing.T) {
	w, body := do(t, newServer(t), "GET", "/api/candles?symbol=BTCUSDT&interval=1d&days=100000", "")
	wantStatus(t, w, http.StatusBadRequest)
	msg, _ := body["error"].(string)
	if strings.Contains(msg, "startTime") || strings.Contains(msg, "http 400") {
		t.Fatalf("a provider's raw error must not reach the user: %q", msg)
	}
}

func TestRejectsNonsenseParameters(t *testing.T) {
	h := newServer(t)
	for _, target := range []string{
		"/api/candles?symbol=BTCUSDT&interval=1d&days=-5",
		"/api/candles?symbol=BTCUSDT&interval=1d&days=abc",
		"/api/candles?symbol=BTCUSDT&interval=1d&start=notadate",
		"/api/candles?interval=1d",
	} {
		w, _ := do(t, h, "GET", target, "")
		wantStatus(t, w, http.StatusBadRequest)
	}
}

func TestAcceptsAReasonableWindow(t *testing.T) {
	w, body := do(t, newServer(t), "GET", "/api/candles?symbol=BTCUSDT&interval=1d&days=30", "")
	wantStatus(t, w, http.StatusOK)
	if got := len(body["candles"].([]any)); got < 25 || got > 31 {
		t.Fatalf("want about 30 bars, got %d", got)
	}
	if body["symbol"] != "binance:BTCUSDT" {
		t.Fatalf("the response should name the canonical symbol, got %v", body["symbol"])
	}
}

func TestProviderFailureIsABadGateway(t *testing.T) {
	h := newServer(t, &catchAll{stubProvider{name: "broken", err: fmt.Errorf("sağlayıcı çöktü")}})
	w, _ := do(t, h, "GET", "/api/candles?symbol=BTCUSDT&interval=1d&days=5", "")
	wantStatus(t, w, http.StatusBadGateway)
}

/* ── B12: Host guard ────────────────────────────────────────────────── */

func TestRejectsForeignHostHeader(t *testing.T) {
	h := newServer(t)
	r := httptest.NewRequest("GET", "/api/health", nil)
	r.Host = "evil.example.com"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("a rebinding host must be refused, got %d", w.Code)
	}
}

func TestAcceptsLoopbackHosts(t *testing.T) {
	h := newServer(t)
	for _, host := range []string{"localhost:8711", "127.0.0.1:8711", "[::1]:8711"} {
		r := httptest.NewRequest("GET", "/api/health", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s must be accepted, got %d", host, w.Code)
		}
	}
}

/* ── ledger ─────────────────────────────────────────────────────────── */

func TestTradeLifecycle(t *testing.T) {
	h := newServer(t)
	w, body := do(t, h, "POST", "/api/trades",
		`{"symbol":"BTCUSDT","side":"buy","qty":2,"price":100,"fee":1,"time":"2025-01-02"}`)
	wantStatus(t, w, http.StatusCreated)
	if body["symbol"] != "binance:BTCUSDT" {
		t.Fatalf("the ledger should store the canonical symbol, got %v", body["symbol"])
	}
	id := int64(body["id"].(float64))

	w, _ = do(t, h, "GET", "/api/trades", "")
	wantStatus(t, w, http.StatusOK)

	w, _ = do(t, h, "DELETE", fmt.Sprintf("/api/trades/%d", id), "")
	wantStatus(t, w, http.StatusNoContent)

	w, _ = do(t, h, "DELETE", fmt.Sprintf("/api/trades/%d", id), "")
	wantStatus(t, w, http.StatusNotFound)
}

func TestTradeValidation(t *testing.T) {
	h := newServer(t)
	for _, body := range []string{
		`{"symbol":"BTCUSDT","side":"hold","qty":1,"price":1}`,
		`{"symbol":"BTCUSDT","side":"buy","qty":0,"price":1}`,
		`{"symbol":"BTCUSDT","side":"buy","qty":1,"price":-1}`,
		`{"symbol":"BTCUSDT","side":"buy","qty":1,"price":1,"fee":-5}`,
		`{"symbol":"BTCUSDT","side":"buy","qty":1,"price":1,"time":"yesterday"}`,
		`{"symbol":"","side":"buy","qty":1,"price":1}`,
		`not json`,
	} {
		w, _ := do(t, h, "POST", "/api/trades", body)
		wantStatus(t, w, http.StatusBadRequest)
	}
}

func TestPortfolioWithEmptyLedger(t *testing.T) {
	w, body := do(t, newServer(t), "GET", "/api/portfolio", "")
	wantStatus(t, w, http.StatusOK)
	if got := body["positions"].([]any); len(got) != 0 {
		t.Fatalf("want no positions, got %v", got)
	}
}

/* ── backtest ───────────────────────────────────────────────────────── */

func TestBacktestRuns(t *testing.T) {
	w, body := do(t, newServer(t), "POST", "/api/backtest",
		`{"symbol":"BTCUSDT","interval":"1d","days":120,"strategy":"buy_hold","initialCash":1000}`)
	wantStatus(t, w, http.StatusOK)
	m := body["metrics"].(map[string]any)
	if m["bars"].(float64) < 100 {
		t.Fatalf("want a full simulation, got %v bars", m["bars"])
	}
}

func TestBacktestValidation(t *testing.T) {
	h := newServer(t)
	for _, body := range []string{
		`{"interval":"1d","strategy":"buy_hold"}`,
		`{"symbol":"BTCUSDT","interval":"1d"}`,
		`{"symbol":"BTCUSDT","interval":"1d","strategy":"nope","days":30}`,
		`{"symbol":"BTCUSDT","interval":"1m","strategy":"buy_hold","days":400}`,
		`broken`,
	} {
		w, _ := do(t, h, "POST", "/api/backtest", body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("want 400 for %s, got %d: %s", body, w.Code, w.Body.String())
		}
	}
}

// Infinite and NaN metrics have no JSON form; the response must stay valid.
func TestBacktestWithNoLosingTradeStillEncodes(t *testing.T) {
	w, body := do(t, newServer(t), "POST", "/api/backtest",
		`{"symbol":"BTCUSDT","interval":"1d","days":60,"strategy":"buy_hold","initialCash":1000}`)
	wantStatus(t, w, http.StatusOK)
	if body == nil {
		t.Fatal("the response must be parseable JSON")
	}
	m := body["metrics"].(map[string]any)
	if _, present := m["profitFactor"]; !present {
		t.Fatal("profitFactor must be present, as null if undefined")
	}
}

// TestLoggingWrapperKeepsTheResponseFlushable is the regression guard for the
// access log's status wrapper. The compressor sitting beneath it decides whether
// a response may stream by asserting http.Flusher on its own writer, so a
// wrapper that swallowed Flush would silently stall the live event stream while
// every ordinary request still looked fine.
func TestLoggingWrapperKeepsTheResponseFlushable(t *testing.T) {
	var flushable bool
	h := (&Server{}).logging(compress(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, flushable = w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: hi\n\n"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	})))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/live", nil))

	if !flushable {
		t.Fatal("handler lost http.Flusher: event streams would stall")
	}
	if got := rec.Body.String(); got != "data: hi\n\n" {
		t.Fatalf("event not delivered verbatim: %q", got)
	}
	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Fatalf("event stream must not be compressed, got %q", enc)
	}
}

// TestLoggingWrapperReportsTheStatus checks the wrapper records what the handler
// sent, and reports the implicit 200 for a handler that only wrote a body.
func TestLoggingWrapperReportsTheStatus(t *testing.T) {
	for _, tc := range []struct {
		name string
		fn   func(http.ResponseWriter)
		want int
	}{
		{"explicit", func(w http.ResponseWriter) { w.WriteHeader(http.StatusTeapot) }, http.StatusTeapot},
		{"implicit", func(w http.ResponseWriter) { w.Write([]byte("ok")) }, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lw := &loggedWriter{ResponseWriter: httptest.NewRecorder()}
			tc.fn(lw)
			if got := lw.code(); got != tc.want {
				t.Fatalf("want %d, got %d", tc.want, got)
			}
		})
	}
}
