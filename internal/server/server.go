// Package server exposes the HTTP API and serves the web panel.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trader/internal/backtest"
	"trader/internal/feed"
	"trader/internal/market"
	"trader/internal/portfolio"
	"trader/internal/store"
)

// Server wires the HTTP handlers to the feed and the store.
type Server struct {
	feed  *feed.Feed
	store *store.Store
	web   fs.FS
}

// New returns a server serving the panel from webFS.
func New(f *feed.Feed, st *store.Store, webFS fs.FS) *Server {
	return &Server{feed: f, store: st, web: webFS}
}

// Handler builds the router.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/meta", s.meta)
	mux.HandleFunc("GET /api/candles", s.candles)
	mux.HandleFunc("GET /api/quote", s.quote)
	mux.HandleFunc("POST /api/backtest", s.backtest)
	mux.HandleFunc("GET /api/trades", s.listTrades)
	mux.HandleFunc("POST /api/trades", s.addTrade)
	mux.HandleFunc("DELETE /api/trades/{id}", s.deleteTrade)
	mux.HandleFunc("GET /api/portfolio", s.portfolio)
	mux.Handle("/", http.FileServer(http.FS(s.web)))
	return logging(mux)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %s", r.Method, r.URL.RequestURI(), time.Since(start).Round(time.Millisecond))
		}
	})
}

// writeJSON marshals before touching the response, so a marshal failure becomes
// an honest 500 rather than a 200 with a truncated body.
func writeJSON(w http.ResponseWriter, code int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		log.Printf("encode response: %v", err)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"yanıt oluşturulamadı"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	w.Write(body)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now().UTC()})
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	ivs := market.Intervals()
	names := make([]string, len(ivs))
	for i, iv := range ivs {
		names[i] = string(iv)
	}
	provs := []string{}
	for _, p := range s.feed.Reg.Providers() {
		provs = append(provs, p.Name())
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
		days = n
	}
	return end.AddDate(0, 0, -days), end, nil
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
	cs, err := s.feed.Candles(r.Context(), symbol, iv, start, end)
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
	price, ts, err := s.feed.LastPrice(r.Context(), symbol)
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

	cs, err := s.feed.Candles(r.Context(), req.Symbol, req.Interval, start, end)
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
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) listTrades(w http.ResponseWriter, r *http.Request) {
	ts, err := s.store.Trades()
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
	id, err := s.store.AddTrade(t)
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
	if err := s.store.DeleteTrade(id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) portfolio(w http.ResponseWriter, r *http.Request) {
	trades, err := s.store.Trades()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, portfolio.Build(trades, s.quotes(r.Context(), trades)))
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
	for sym := range symbols {
		go func(sym string) {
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
