// Package server exposes the HTTP API and serves the web panel.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"trader/internal/alerts"
	"trader/internal/bot"
	"trader/internal/chartimg"
	"trader/internal/demo"

	"trader/internal/backtest"
	"trader/internal/calendar"
	"trader/internal/feed"
	"trader/internal/health"
	"trader/internal/live"
	"trader/internal/market"
	"trader/internal/news"
	"trader/internal/notify"
	"trader/internal/portfolio"
	"trader/internal/prop"
	"trader/internal/propwatch"
	"trader/internal/store"
)

// Server wires the HTTP handlers to the feed and the store.
type Server struct {
	feed  *feed.Feed
	store *store.Store
	web   fs.FS
	host  string // hostname part of the listen address, for the Host guard

	// The panel's themes as a chart drawn here wears them, read once (chartTheme).
	themes     sync.Once
	themesRead map[string]chartimg.Theme

	// Set by Attach. Nil when the server runs without live collectors, which is
	// how the handler tests exercise the API.
	hub     *live.Hub
	manager *live.Manager
	news    *news.Collector

	// Event streams wait on these to re-read what their page may be shown
	// live (liveinterest.go): accountWake by owner, for the account's
	// symbols in the store; chartWake by viewerKey, for the session's charts,
	// which need no store read.
	accountWake, chartWake wakeups

	streams streamCount // open live streams by account (terminal.go)

	langs sync.Map // each account's language, as last read (language.go)

	// Identity (identity.go). sessions is set by EnableSessions and is the
	// only mode main installs; soleOwner exists for handler tests. With
	// neither, every request is refused.
	sessions  *sessionManager
	soleOwner string

	assets http.Handler

	// Sign-up and password reset (signup.go).
	mailer    Mailer
	publicURL string
	limits    *signupLimits

	seedMu sync.Mutex
	seeded map[string]bool // accounts already given their starting watchlist
	// activeOn is the last day each account was recorded as here
	// (returns.go); seedMu guards it too.
	activeOn map[string]string

	// alerts watches live prices for the alerts people set (alerts.go). Nil
	// in handler tests; its methods are nil-safe.
	alerts *alerts.Engine

	// demo runs the demo account (demo.go). Nil in handler tests, where the
	// demo endpoints answer that it is off.
	demo *demo.Engine

	// tg sends to Telegram (telegram.go): the owner's chat and, when set up,
	// a group. Nil when Telegram is not set up; its methods are nil-safe.
	tg *notify.Telegram
	// bot answers what is written to the Telegram bot (telegrambot.go); built
	// with tg by SetTelegram.
	bot *bot.Bot

	// push sends to the browsers people turned notifications on in
	// (push.go). Nil until EnablePush; its paths are then no-ops.
	push *pushState

	// calendar downloads the economic calendar (calendar.go). Nil in handler
	// tests; the endpoints then serve whatever the store holds.
	calendar *calendar.Collector
	// propWatch reads the prop firms' pages; nil offers the built-in
	// programmes as they are.
	propWatch *propwatch.Watcher

	// reqLimits is every account's request buckets (ratelimit.go).
	reqLimits *limiter

	// guestsOn: visitors may try the panel without an account (guest.go).
	// guestReady: the sample account is built and can be shown.
	guestsOn   atomic.Bool
	guestSweep sync.Mutex // forgetGuests
	guestReady atomic.Bool

	// liveGzip bounds the live streams compressed at once (livegzip.go).
	liveGzip liveGzip

	// The Sistem page (syshealth.go): the board the parts report to, where
	// the off-site backup leaves its result, the day's 5xx answers and when
	// the server started.
	board      *health.Board
	offsiteDir string
	errs       serverErrors
	started    time.Time
}

// New returns a server serving the panel from webFS. addr is the listen address,
// used to decide which Host headers are legitimate.
func New(f *feed.Feed, st *store.Store, webFS fs.FS, addr string) *Server {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	s := &Server{feed: f, store: st, web: webFS, host: host,
		reqLimits: newLimiter(), liveGzip: newLiveGzip(), started: time.Now()}
	s.assets = newPanels(webFS, os.Getenv("TRADER_MINIFY") != "0", s.langOf)
	return s
}

// handlerTimeout bounds a single request's work. Unlike the server's
// WriteTimeout it cancels the request context, so an abandoned request stops
// its own work. Candle downloads are the exception: they are finished and
// kept for the next reader, within the feed's own fetchTimeout.
const handlerTimeout = 90 * time.Second

// maxBars caps how much history one request may ask for. Without it a single
// tab could ask for years of 1-minute bars and pin hundreds of megabytes.
const maxBars = 200_000

// Handler builds the router.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.Handle("GET /favicon.ico", http.RedirectHandler("/icon-192.png", http.StatusMovedPermanently))
	mux.HandleFunc("GET /api/meta", s.meta)
	mux.HandleFunc("GET /api/candles", s.candles)
	mux.HandleFunc("GET /api/quote", s.quote)
	mux.HandleFunc("POST /api/backtest", s.backtest)
	s.routeProp(mux)
	s.routePropAccount(mux)
	s.routeJournal(mux)
	s.routeDemo(mux)
	s.routeBook(mux)
	s.routeInstrument(mux)
	mux.HandleFunc("GET /api/trades", s.listTrades)
	mux.HandleFunc("POST /api/trades", s.addTrade)
	mux.HandleFunc("DELETE /api/trades/{id}", s.deleteTrade)
	mux.HandleFunc("GET /api/portfolio", s.portfolio)
	mux.HandleFunc("GET /api/resolve", s.resolve)
	s.routeTerminal(mux)
	s.routeKeyLevels(mux)
	s.routeICT(mux)
	s.routeAlerts(mux)
	s.routeTelegram(mux)
	s.routeTelegramLink(mux)
	s.routePush(mux)
	s.routeICTAlerts(mux)
	s.routeCalendar(mux)
	s.routeAuth(mux)
	mux.HandleFunc("GET /api/admin/health", s.adminHealth)
	mux.HandleFunc("GET /api/admin/returns", s.adminReturns)
	s.routePropRules(mux)
	mux.Handle("/", s.assets)
	return s.logging(s.guardHost(crossOrigin(securityHeaders(compress(s.pickLanguage(s.withOwner(s.language(s.limit(s.guestGate(mux))))))))))
}

// guardHost rejects requests whose Host header is not one this server answers
// for. A browser pointed at an attacker-controlled name that resolves to
// 127.0.0.1 would otherwise reach the local ledger; there is no auth to stop it.
func (s *Server) guardHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		switch strings.ToLower(host) {
		case "localhost", "127.0.0.1", "::1", "[::1]", "":
		default:
			if !strings.EqualFold(host, s.host) {
				writeErr(w, http.StatusForbidden, fmt.Errorf("beklenmeyen Host başlığı %q", host))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// logging writes the access log for the API and counts every 5xx answer for
// the Sistem page.
func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lw := &loggedWriter{ResponseWriter: w}
		next.ServeHTTP(lw, r)
		if lw.code() >= 500 {
			s.errs.add(time.Now(), r.Method+" "+r.URL.Path)
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %d %s", r.Method, r.URL.RequestURI(), lw.code(),
				time.Since(start).Round(time.Millisecond))
		}
	})
}

// loggedWriter remembers the status so the access log can report it. It must
// forward Flush: this is the outermost wrapper, and the compressor below it
// asks its own writer for http.Flusher to decide whether a response may stream.
// A wrapper without Flush would fail that assertion and stall every event
// stream, which is the whole live feed.
type loggedWriter struct {
	http.ResponseWriter
	status int
}

func (l *loggedWriter) WriteHeader(status int) {
	if l.status == 0 {
		l.status = status
	}
	l.ResponseWriter.WriteHeader(status)
}

// code reports the status actually sent; a handler that only wrote a body sent
// the implicit 200.
func (l *loggedWriter) code() int {
	if l.status == 0 {
		return http.StatusOK
	}
	return l.status
}

func (l *loggedWriter) Flush() {
	if f, ok := l.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// writeJSON marshals before touching the response, so a marshal failure becomes
// an honest 500 rather than a 200 with a truncated body.
func writeJSON(w http.ResponseWriter, code int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		log.Printf("encode response: %v", err)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"yanıt oluşturulamadı","code":"internal"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	w.Write(body)
}

// writeErr answers with an error and its code (errcode.go).
func writeErr(w http.ResponseWriter, code int, err error) {
	// An account out of room is told so whatever the handler makes of a store
	// that refused: it is neither a bad request nor a fault.
	var full *store.FullError
	if errors.As(err, &full) {
		code, err = http.StatusConflict, full
	}
	writeJSON(w, code, errorBody(code, err))
}

// health answers without a session, so it says nothing but "up". With
// deep=1 it also runs a query over the tables a migration touches: the deploy
// check uses it, because a migration can log cleanly and still leave a schema
// that fails on first use, and after sign-in arrived there is no longer an
// unauthenticated data endpoint to probe instead.
// Version is the milestone the service belongs to: the CHANGELOG's latest
// release. Fixes between milestones do not change it; Build tells them apart.
const Version = "1.17.0"

// Build is the commit the binary was built from, set by deploy.sh
// (-ldflags "-X trader/internal/server.Build=…"); "dev" for a local build.
var Build = "dev"

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("deep") == "1" {
		if err := s.store.SchemaCheck(); err != nil {
			log.Printf("health: şema denetimi: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now().UTC(), "version": Version, "build": Build})
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	ivs := market.Intervals()
	names := make([]string, len(ivs))
	for i, iv := range ivs {
		names[i] = string(iv)
	}
	type providerMeta struct {
		Name      string   `json:"name"`
		Intervals []string `json:"intervals"`
	}
	provs := []providerMeta{}
	for _, p := range s.feed.Reg.Providers() {
		pm := providerMeta{Name: p.Name()}
		for _, iv := range p.Intervals() {
			pm.Intervals = append(pm.Intervals, string(iv))
		}
		provs = append(provs, pm)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"intervals":  names,
		"providers":  provs,
		"strategies": backtest.Strategies(),
		"examples": []map[string]string{
			{"symbol": "BTCUSDT", "label": "Bitcoin / USDT (Binance)"},
			{"symbol": "ETHUSDT", "label": "Ethereum / USDT (Binance)"},
			{"symbol": "yahoo:EURUSD=X", "label": "EUR/USD (Yahoo)"},
			{"symbol": "yahoo:USDTRY=X", "label": "USD/TRY (Yahoo)"},
			{"symbol": "yahoo:GC=F", "label": "Altın vadeli (Yahoo)"},
			{"symbol": "yahoo:CL=F", "label": "Ham petrol vadeli (Yahoo)"},
			{"symbol": "yahoo:SI=F", "label": "Gümüş vadeli (Yahoo)"},
			{"symbol": "yahoo:^GSPC", "label": "S&P 500 (Yahoo)"},
		},
	})
}

// window resolves the requested time range from start/end/days query parameters.
func window(q map[string][]string, defaultDays int) (time.Time, time.Time, error) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return strings.TrimSpace(v[0])
		}
		return ""
	}
	end := time.Now().UTC()
	if v := get("end"); v != "" {
		t, err := parseTime(v)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("end: %w", err)
		}
		end = t
	}
	if v := get("start"); v != "" {
		t, err := parseTime(v)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("start: %w", err)
		}
		return t, end, nil
	}
	days := defaultDays
	if v := get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return time.Time{}, time.Time{}, fmt.Errorf("days: pozitif tam sayı olmalı")
		}
		if n > maxDays {
			return time.Time{}, time.Time{}, fmt.Errorf("days en fazla %d olabilir (istenen %d)", maxDays, n)
		}
		days = n
	}
	return end.AddDate(0, 0, -days), end, nil
}

// maxDays bounds the requested history. Beyond this the start time runs off
// into negative timestamps and providers answer with raw parameter errors.
const maxDays = 7300 // 20 years

// checkWindow rejects a request whose bar count would be unreasonable. The
// window is refused outright rather than quietly trimmed: silently returning a
// shorter series than asked for is how wrong numbers reach the screen.
func checkWindow(iv market.Interval, start, end time.Time) error {
	d := iv.Duration()
	if d <= 0 {
		return nil
	}
	if bars := end.Sub(start) / d; bars > maxBars {
		return fmt.Errorf("aralık çok geniş: %s periyodunda ~%d bar isteniyor, üst sınır %d — daha kısa aralık veya daha büyük periyot seçin",
			iv, bars, maxBars)
	}
	return nil
}

func parseTime(v string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("tarih çözümlenemedi: %q (örn. 2024-01-31)", v)
}

func (s *Server) candles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	symbol := q.Get("symbol")
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}
	iv := market.Interval(orDefault(q.Get("interval"), "1d"))
	start, end, err := window(q, 365)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := checkWindow(iv, start, end); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if isGuest(r) {
		var some bool
		if start, some = guestWindow(iv, start, end, time.Now()); !some {
			canon, _ := s.feed.Canonical(symbol)
			writeJSON(w, http.StatusOK, map[string]any{"symbol": canon, "interval": iv, "candles": []market.Candle{}})
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()
	cs, err := s.feed.Candles(ctx, symbol, iv, start, end)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	canon, _ := s.feed.Canonical(symbol)
	writeJSON(w, http.StatusOK, map[string]any{"symbol": canon, "interval": iv, "candles": cs})
}

func (s *Server) quote(w http.ResponseWriter, r *http.Request) {
	symbol := r.URL.Query().Get("symbol")
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()
	price, ts, err := s.feed.LastPrice(ctx, symbol)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	canon, _ := s.feed.Canonical(symbol)
	writeJSON(w, http.StatusOK, map[string]any{"symbol": canon, "price": price, "time": ts})
}

type backtestRequest struct {
	Symbol      string          `json:"symbol"`
	Interval    market.Interval `json:"interval"`
	Start       string          `json:"start"`
	End         string          `json:"end"`
	Days        int             `json:"days"`
	Strategy    string          `json:"strategy"`
	Params      backtest.Params `json:"params"`
	InitialCash float64         `json:"initialCash"`
	FeeBps      float64         `json:"feeBps"`
	SlippageBps float64         `json:"slippageBps"`
	AllowShort  bool            `json:"allowShort"`
	// Risk and exits; all optional. See backtest.Config.
	StopATR     float64 `json:"stopAtr"`
	ATRPeriod   int     `json:"atrPeriod"`
	TakeProfitR float64 `json:"takeProfitR"`
	RiskPct     float64 `json:"riskPct"`
	MaxLeverage float64 `json:"maxLeverage"`
	TestPct     float64 `json:"testPct"`
	// PropProfileID asks for the simulation to be judged against a stored firm
	// rule set as well as scored on its own terms. A strategy can be profitable
	// and still have closed the account on the way.
	PropProfileID int64 `json:"propProfileId"`
}

func (s *Server) backtest(w http.ResponseWriter, r *http.Request) {
	var req backtestRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	if req.Symbol == "" || req.Strategy == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol ve strategy gerekli"))
		return
	}
	if req.Interval == "" {
		req.Interval = market.Day1
	}
	q := map[string][]string{}
	if req.Start != "" {
		q["start"] = []string{req.Start}
	}
	if req.End != "" {
		q["end"] = []string{req.End}
	}
	if req.Days > 0 {
		q["days"] = []string{strconv.Itoa(req.Days)}
	}
	start, end, err := window(q, 730)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := checkWindow(req.Interval, start, end); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()

	cs, err := s.feed.Candles(ctx, req.Symbol, req.Interval, start, end)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	canon, _ := s.feed.Canonical(req.Symbol)
	res, err := backtest.Run(cs, backtest.Config{
		Symbol:      canon,
		Interval:    req.Interval,
		Strategy:    req.Strategy,
		Params:      req.Params,
		InitialCash: req.InitialCash,
		FeeBps:      req.FeeBps,
		SlippageBps: req.SlippageBps,
		AllowShort:  req.AllowShort,
		StopATR:     req.StopATR,
		ATRPeriod:   req.ATRPeriod,
		TakeProfitR: req.TakeProfitR,
		RiskPct:     req.RiskPct,
		MaxLeverage: req.MaxLeverage,
		TestPct:     req.TestPct,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.PropProfileID == 0 {
		writeJSON(w, http.StatusOK, res)
		return
	}

	profile, err := s.store.PropProfile(owner(r), req.PropProfileID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// The account is evaluated on the deposit the profile names, not the cash the
	// simulation happened to run with, so the percentages mean what the firm
	// means by them.
	report, err := propReport(profile, res)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		*backtest.Result
		Prop *prop.Report `json:"prop"`
	}{res, report})
}

// resolve tells the panel which provider a symbol belongs to and which bar
// sizes that provider actually serves, so the interval menu cannot offer a
// combination that is guaranteed to fail.
func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	symbol := r.URL.Query().Get("symbol")
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}
	p, sym, err := s.feed.Reg.Resolve(symbol)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ivs := []string{}
	for _, iv := range p.Intervals() {
		ivs = append(ivs, string(iv))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"symbol":    p.Name() + ":" + sym,
		"provider":  p.Name(),
		"intervals": ivs,
	})
}

func (s *Server) listTrades(w http.ResponseWriter, r *http.Request) {
	ts, err := s.store.Trades(owner(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, ts)
}

type tradeRequest struct {
	Time   string  `json:"time"`
	Symbol string  `json:"symbol"`
	Side   string  `json:"side"`
	Qty    float64 `json:"qty"`
	Price  float64 `json:"price"`
	Fee    float64 `json:"fee"`
	Note   string  `json:"note"`
}

func (s *Server) addTrade(w http.ResponseWriter, r *http.Request) {
	var req tradeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	side := strings.ToLower(strings.TrimSpace(req.Side))
	if side != "buy" && side != "sell" {
		writeErr(w, http.StatusBadRequest, errors.New(`side "buy" veya "sell" olmalı`))
		return
	}
	if req.Qty <= 0 || req.Price <= 0 {
		writeErr(w, http.StatusBadRequest, errors.New("qty ve price pozitif olmalı"))
		return
	}
	if req.Fee < 0 {
		writeErr(w, http.StatusBadRequest, errors.New("fee negatif olamaz"))
		return
	}
	canon, err := s.feed.Canonical(req.Symbol)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ts := time.Now().UTC()
	if req.Time != "" {
		if ts, err = parseTime(req.Time); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	t := store.Trade{Time: ts, Symbol: canon, Side: side, Qty: req.Qty, Price: req.Price, Fee: req.Fee, Note: req.Note}
	id, err := s.store.AddTrade(owner(r), t)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	t.ID = id
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) deleteTrade(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz id"))
		return
	}
	if err := s.store.DeleteTrade(owner(r), id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) portfolio(w http.ResponseWriter, r *http.Request) {
	trades, err := s.store.Trades(owner(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()
	writeJSON(w, http.StatusOK, portfolio.Build(trades, s.quotes(ctx, trades)))
}

// quotes fetches the latest price for every symbol in the ledger, in parallel.
func (s *Server) quotes(ctx context.Context, trades []store.Trade) map[string]portfolio.Quote {
	symbols := map[string]bool{}
	for _, t := range trades {
		symbols[t.Symbol] = true
	}
	type result struct {
		symbol string
		q      portfolio.Quote
		ok     bool
	}
	ch := make(chan result, len(symbols))
	// A crowded ledger firing one request per symbol at once earns a 429 from
	// the provider; a small window keeps it polite and still fast.
	sem := make(chan struct{}, 4)
	for sym := range symbols {
		go func(sym string) {
			sem <- struct{}{}
			defer func() { <-sem }()
			price, ts, err := s.feed.LastPrice(ctx, sym)
			ch <- result{sym, portfolio.Quote{Price: price, Time: ts}, err == nil}
		}(sym)
	}
	out := make(map[string]portfolio.Quote, len(symbols))
	for range symbols {
		if r := <-ch; r.ok {
			out[r.symbol] = r.q
		}
	}
	return out
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}
