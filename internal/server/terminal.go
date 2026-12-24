package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"trader/internal/lang"
	"trader/internal/live"
	"trader/internal/market"
	"trader/internal/news"
	"trader/internal/store"
)

// Attach wires the live collectors and the news feed into the server. It is
// separate from New so the API tests can exercise the request handlers without
// starting any background collector.
func (s *Server) Attach(hub *live.Hub, mgr *live.Manager, nc *news.Collector) {
	s.hub, s.manager, s.news = hub, mgr, nc
}

// defaultWatchlist seeds a first run so the terminal opens with something on
// screen rather than an empty list the user has to fill before seeing anything.
//
// Mostly USD-quoted, mirroring the default Market Watch of a MatchTrader/MT5
// terminal: the majors, gold and silver, WTI, and the two most-traded US
// indices. USDTRY stays for the Turkish desk this panel is built for; the
// display names shown for the metals and indices are translated to their
// industry symbol (XAUUSD, US500…) in ticker(), even though the data behind
// them is a futures contract or an index proxy.
var defaultWatchlist = []string{
	"binance:BTCUSDT", "binance:ETHUSDT", "binance:SOLUSDT",
	"yahoo:EURUSD=X", "yahoo:GBPUSD=X", "yahoo:USDJPY=X",
	"yahoo:AUDUSD=X", "yahoo:USDCAD=X", "yahoo:USDCHF=X", "yahoo:USDTRY=X",
	"binancef:XAUUSDT", "binancef:XAGUSDT", "binancef:CLUSDT",
	"hl:SP500", "hl:XYZ100",
}

// Resubscribe points the collectors at every account's watched symbols. main
// calls it once at start-up; accounts get their starting list on first sign-in
// (seedOnce), not here.
func (s *Server) Resubscribe() {
	s.resubscribe()
}

// seedWatchlist gives an account the starting list if it has none. Every
// account begins from the same defaults and diverges from there; a brand new
// sign-in should land on a working terminal, not an empty panel.
func (s *Server) seedWatchlist(owner, code string) {
	items, err := s.store.Watchlist(owner)
	if err == nil && len(items) == 0 {
		for _, sym := range defaultWatchlist {
			if err := s.store.AddWatch(owner, sym); err != nil {
				break
			}
		}
		// The collectors only learn of a list when told: without this a new
		// account opened onto a list whose prices never moved until the
		// service happened to restart.
		s.liveSymbolsChanged(owner)
	}
	// News sources come from the same starting point. Seeding is recorded in
	// the store rather than inferred from row count, so an account that cleared
	// its feeds on purpose is not handed them back.
	if s.news != nil {
		if err := s.news.SeedFor(owner, code == lang.English); err != nil {
			log.Printf("server: %s için haber kaynakları kurulamadı: %v", owner, err)
		}
	}
}

// routeTerminal registers the three pages' endpoints.
func (s *Server) routeTerminal(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/live", s.live)

	mux.HandleFunc("GET /api/watchlist", s.watchlist)
	mux.HandleFunc("POST /api/watchlist", s.watchAdd)
	mux.HandleFunc("DELETE /api/watchlist", s.watchRemove)
	mux.HandleFunc("POST /api/watchlist/favorite", s.watchFavorite)
	mux.HandleFunc("POST /api/watchlist/order", s.watchReorder)

	mux.HandleFunc("GET /api/news", s.newsList)
	mux.HandleFunc("GET /api/news/sources", s.newsSources)
	mux.HandleFunc("POST /api/news/sources", s.newsAddSource)
	mux.HandleFunc("DELETE /api/news/sources", s.newsRemoveSource)
	mux.HandleFunc("POST /api/news/sources/enabled", s.newsToggleSource)
	mux.HandleFunc("POST /api/news/refresh", s.newsRefresh)
	mux.HandleFunc("POST /api/news/favorite", s.newsFavorite)
	mux.HandleFunc("GET /api/news/trending", s.newsTrending)

	mux.HandleFunc("GET /api/drawings", s.drawingList)
	mux.HandleFunc("PUT /api/drawings", s.drawingPut)
	mux.HandleFunc("DELETE /api/drawings", s.drawingDelete)

	mux.HandleFunc("GET /api/snapshots", s.snapshotList)
	mux.HandleFunc("POST /api/snapshots", s.snapshotAdd)
	mux.HandleFunc("GET /api/snapshots/{id}", s.snapshotGet)
	mux.HandleFunc("GET /api/snapshots/{id}/image", s.snapshotImage)
	mux.HandleFunc("PATCH /api/snapshots/{id}", s.snapshotUpdate)
	mux.HandleFunc("DELETE /api/snapshots/{id}", s.snapshotDelete)

	mux.HandleFunc("POST /api/chart/active", s.chartActive)
	mux.HandleFunc("GET /api/symbols", s.symbolSearch)
}

/* ── live stream ────────────────────────────────────────────────────────── */

// live streams market events as Server-Sent Events. SSE rather than a WebSocket
// because the flow is one-way and it reconnects on its own.
// maxStreams is how many live streams one account may hold open: a page each,
// on every device a person has. Streams are outside the request limits
// (ratelimit.go), since one lasts as long as its page.
const maxStreams = 20

// streamCount counts the open streams by account.
type streamCount struct {
	mu sync.Mutex
	n  map[string]int
}

func (c *streamCount) enter(owner string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n[owner] >= maxStreams {
		return false
	}
	if c.n == nil {
		c.n = map[string]int{}
	}
	c.n[owner]++
	return true
}

func (c *streamCount) leave(owner string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n[owner]--; c.n[owner] <= 0 {
		delete(c.n, owner)
	}
}

func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	if s.hub == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("canlı akış kapalı"))
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, say("akış desteklenmiyor"))
		return
	}
	if !s.streams.enter(owner(r)) {
		w.Header().Set("Retry-After", "30")
		writeErr(w, http.StatusTooManyRequests, fmt.Errorf("Bu hesap en fazla %d sayfada canlı izlenebilir. Açık sayfalardan birini kapat.", maxStreams))
		return
	}
	defer s.streams.leave(owner(r))
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	out := s.liveOutput(w, r, flusher) // livegzip.go
	defer out.close()
	w.WriteHeader(http.StatusOK)

	own, viewer, english := owner(r), viewerKey(r), s.langOf(r) == lang.English
	sub := s.hub.SubscribeFor(own)
	defer sub.Close()
	events := sub.C

	send := func(ev live.Event) bool {
		frame, err := ev.Frame() // shared with every stream the hub sent it to
		if err != nil {
			return true
		}
		if english {
			frame = liveText(ev.Type, frame)
		}
		return out.write(frame) == nil
	}

	// Only what this page shows: see interestOf. Each wait is taken before
	// the read it guards, so a change made while reading still wakes the
	// loop below. An account's change wakes only its own streams, and a
	// session's charts only that session's (wakeups).
	accountWait, leaveAccount := s.accountWake.join(own)
	defer leaveAccount()
	chartWait, leaveCharts := s.chartWake.join(viewer)
	defer leaveCharts()
	accountChanged, chartsChanged := accountWait(), chartWait()
	syms, symsOK := s.accountSymbols(own)
	want := s.interestOf(syms, symsOK, viewer)

	// The hub then sends only what the page shows. The subscription took
	// everything until now, and the check below still drops what is not
	// wanted, so nothing published in between is missed or let through.
	// Narrowing comes before reading the latest quotes: a quote published
	// after the read reaches the page through the subscription.
	narrow := func(in *liveInterest) {
		if in == nil {
			sub.Widen()
			return
		}
		sub.Narrow(in.quotes, in.bars)
	}
	narrow(want)

	// Open with everything already known so the page paints immediately instead
	// of waiting for the next tick of every instrument.
	var snapshot []live.Quote
	if want == nil {
		quotes := s.hub.Quotes()
		snapshot = make([]live.Quote, 0, len(quotes))
		for _, q := range quotes {
			snapshot = append(snapshot, q)
		}
	} else {
		snapshot = s.hub.QuotesOf(slices.Collect(maps.Keys(want.quotes)))
	}
	if !send(live.Event{Type: "snapshot", Data: map[string]any{
		"quotes": snapshot, "status": s.hub.Statuses(),
	}}) {
		return
	}

	// Proxies and browsers drop a stream that goes quiet; a comment keeps it warm
	// without looking like an event.
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	// A stream outlives the request that opened it, so the session is checked
	// again every minute: "sign out everywhere" and expiry end open streams
	// too, and an open tab keeps the session's idle clock running.
	recheck := time.NewTicker(streamRecheck)
	defer recheck.Stop()

	// rewant takes the page's new interest and sends the latest price of
	// each symbol it gained.
	rewant := func(next *liveInterest) bool {
		narrow(next)
		for _, q := range s.hub.QuotesOf(next.added(want)) {
			if !send(live.Event{Type: "quote", Data: q}) {
				return false
			}
		}
		want = next
		return true
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case <-recheck.C:
			if s.sessions != nil && !s.sessions.stillValid(r) {
				return
			}
			if s.manager != nil {
				s.manager.KeepChart(viewerKey(r))
			}
		case <-accountChanged:
			accountChanged = accountWait()
			syms, symsOK = s.accountSymbols(own)
			if !rewant(s.interestOf(syms, symsOK, viewer)) {
				return
			}
		case <-chartsChanged:
			// The account's symbols are as last read: only the charts moved.
			chartsChanged = chartWait()
			if !rewant(s.interestOf(syms, symsOK, viewer)) {
				return
			}
		case ev, ok := <-events:
			if !ok {
				return
			}
			// The hub already sends only this account's addressed events and
			// this page's symbols. Both are checked again here: the
			// subscription took everything until it was first narrowed, and
			// a symbol the page dropped may still be queued.
			if ev.Owner != "" && ev.Owner != own {
				continue
			}
			if !want.wants(ev) {
				continue
			}
			if !send(ev) {
				return
			}
		case <-ping.C:
			if out.write(livePing) != nil {
				return
			}
		}
	}
}

// chartActive tells the collectors which charts are open so their candle
// streams are subscribed and the others are dropped. It takes one chart
// ({symbol, interval}) or a layout's worth ({charts: [...]}, at most four).
func (s *Server) chartActive(w http.ResponseWriter, r *http.Request) {
	type ref struct {
		Symbol   string `json:"symbol"`
		Interval string `json:"interval"`
	}
	var req struct {
		ref
		Charts []ref `json:"charts"`
	}
	if err := decode(w, r, &req, 1<<14); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	list := req.Charts
	if len(list) == 0 && req.Symbol != "" {
		list = []ref{req.ref}
	}
	if len(list) > live.MaxViewerCharts {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("en fazla %d chart açık olabilir", live.MaxViewerCharts))
		return
	}
	var refs []live.ChartRef
	var out []ref
	for _, c := range list {
		if c.Symbol == "" {
			continue
		}
		canon, err := s.feed.Canonical(c.Symbol)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if isGuest(r) && !guestSymbols[canon] {
			refuseGuest(w, msgGuestSymbol)
			return
		}
		refs = append(refs, live.ChartRef{Symbol: canon, Interval: c.Interval})
		out = append(out, ref{Symbol: canon, Interval: c.Interval})
	}
	if s.manager != nil {
		s.manager.SetCharts(viewerKey(r), refs)
		s.chartWake.fire(viewerKey(r)) // the session's streams now carry these charts
	}
	resp := map[string]any{"charts": out}
	if len(out) > 0 {
		resp["symbol"], resp["interval"] = out[0].Symbol, out[0].Interval
	}
	writeJSON(w, http.StatusOK, resp)
}

// symbolSearch backs the watchlist's search box. Without it a symbol has to be
// typed exactly, provider prefix and all, which only works if you already know
// how it is spelled.
func (s *Server) symbolSearch(w http.ResponseWriter, r *http.Request) {
	limit := 30
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	if !isGuest(r) {
		writeJSON(w, http.StatusOK, s.feed.Reg.Search(r.URL.Query().Get("q"), limit))
		return
	}
	out := slices.DeleteFunc(s.feed.Reg.Search(r.URL.Query().Get("q"), 200),
		func(m market.Match) bool { return !guestSymbols[m.Symbol] })
	writeJSON(w, http.StatusOK, out[:min(limit, len(out))])
}

/* ── watchlist ──────────────────────────────────────────────────────────── */

// watchRow is a watchlist entry joined with its latest quote.
type watchRow struct {
	store.WatchItem
	Quote *live.Quote `json:"quote,omitempty"`
}

func (s *Server) watchlist(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.Watchlist(owner(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var quotes map[string]live.Quote
	if s.hub != nil {
		quotes = s.hub.Quotes()
	}
	rows := make([]watchRow, 0, len(items))
	for _, it := range items {
		row := watchRow{WatchItem: it}
		if q, ok := quotes[it.Symbol]; ok {
			row.Quote = &q
		}
		rows = append(rows, row)
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *Server) watchAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Symbol string `json:"symbol"`
	}
	if err := decode(w, r, &req, 1<<14); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	canon, err := s.feed.Canonical(req.Symbol)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.priced(r.Context(), canon); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.AddWatch(owner(r), canon); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, store.ErrWatchlistFull) {
			code = http.StatusBadRequest
		}
		writeErr(w, code, err)
		return
	}
	s.liveSymbolsChanged(owner(r))
	writeJSON(w, http.StatusCreated, map[string]string{"symbol": canon})
}

// priced reports whether canon has a price: a listed name that has none would
// be asked for on everyone's behalf from then on (live.Poller). One this server
// has read before needs no asking.
func (s *Server) priced(ctx context.Context, canon string) error {
	if known, err := s.store.HasCandles(canon); err == nil && known {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if q, err := s.feed.Quote(ctx, canon); err == nil && q.Price > 0 {
		return nil
	}
	if p, _, err := s.feed.LastPrice(ctx, canon); err == nil && p > 0 {
		return nil
	}
	return errors.New("Bu sembol için fiyat bulunamadı. Yazımını kontrol et ya da listeden seç.")
}

func (s *Server) watchRemove(w http.ResponseWriter, r *http.Request) {
	symbol := r.URL.Query().Get("symbol")
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}
	if err := s.store.RemoveWatch(owner(r), symbol); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	s.liveSymbolsChanged(owner(r))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) watchFavorite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Symbol   string `json:"symbol"`
		Favorite bool   `json:"favorite"`
	}
	if err := decode(w, r, &req, 1<<14); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetWatchFavorite(owner(r), req.Symbol, req.Favorite); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"symbol": req.Symbol, "favorite": req.Favorite})
}

func (s *Server) watchReorder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Symbols []string `json:"symbols"`
	}
	if err := decode(w, r, &req, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.ReorderWatch(owner(r), req.Symbols); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// liveSymbolsChanged is told that the symbols owner's pages price live
// changed (LiveSymbols: the watchlist, demo orders and positions, open
// trades): the collectors stream them, and the account's own streams re-read
// them. No other account's stream wakes.
func (s *Server) liveSymbolsChanged(owner string) {
	s.resubscribe()
	s.accountWake.fire(owner)
}

// resubscribe pushes every account's symbols to the collectors. Pages are
// not woken here: an alert, say, streams its symbol without any page
// showing it (liveSymbolsChanged wakes the pages that do).
func (s *Server) resubscribe() {
	if s.manager == nil {
		return
	}
	// Every account's symbols, not one account's: the collectors feed a shared
	// quote hub, so a symbol only one person watches still has to stream.
	symbols, err := s.store.AllWatchedSymbols()
	if err != nil {
		return
	}
	// An armed alert needs its price live even when no list or chart shows
	// the symbol: an alert on a pair nobody is looking at is the usual case.
	if extra, err := s.store.AlertSymbols(); err == nil {
		symbols = append(symbols, extra...)
	}
	// So does an open position the prop panel is floating.
	if extra, err := s.store.OpenJournalSymbols(time.Now().Add(-livePositionAge)); err == nil {
		symbols = append(symbols, extra...)
	}
	// And a demo order or position, which fills and stops on the server.
	if extra, err := s.store.DemoSymbols(); err == nil {
		symbols = append(symbols, extra...)
	}
	s.manager.SetWatchlist(symbols)
}

/* ── news ───────────────────────────────────────────────────────────────── */

func (s *Server) newsList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := store.NewsQuery{
		Owner:         owner(r),
		Symbol:        strings.TrimSpace(q.Get("symbol")),
		Search:        strings.TrimSpace(q.Get("q")),
		OnlyFavorites: q.Get("favorites") == "1",
	}
	if v := q.Get("sources"); v != "" {
		query.Sources = strings.Split(v, ",")
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			query.Limit = n
		}
	}
	for _, f := range []struct {
		key string
		dst *time.Time
	}{{"since", &query.Since}, {"until", &query.Until}, {"before", &query.Before}} {
		if v := q.Get(f.key); v != "" {
			t, err := parseTime(v)
			if err != nil {
				writeErr(w, http.StatusBadRequest, fmt.Errorf("%s: %w", f.key, err))
				return
			}
			*f.dst = t
		}
	}
	query.BeforeID = q.Get("before_id")
	if len(query.Sources) == 0 && s.sampleInEnglish(r) {
		query.Sources = s.sampleNews(query.Owner)
	}
	items, err := s.store.News(query)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) newsSources(w http.ResponseWriter, r *http.Request) {
	counts, err := s.store.NewsCounts()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	configured, err := s.store.NewsSourcesFor(owner(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// The count comes from the shared headline table, keyed by the feed's
	// address: how many stories that feed holds, whoever else follows it.
	// Refused says the feed turned the collector away (401/403) lately, so a
	// count that stopped growing has its reason next to it.
	type row struct {
		store.NewsSource
		Count   int  `json:"count"`
		Refused bool `json:"refused,omitempty"`
	}
	rows := make([]row, 0, len(configured))
	turkish, english := news.InTurkish(), s.sampleInEnglish(r)
	for _, src := range configured {
		src.Enabled = src.Enabled && !(english && turkish[src.URL])
		rows = append(rows, row{NewsSource: src, Count: counts[src.URL], Refused: s.news != nil && s.news.Refused(src.URL)})
	}
	writeJSON(w, http.StatusOK, rows)
}

// The sample account is one for every visitor, set up by nobody: its Turkish
// feeds are off for those who read it in English.
func (s *Server) sampleInEnglish(r *http.Request) bool {
	return inSample(r) && s.langOf(r) == lang.English
}

func (s *Server) sampleNews(owner string) []string {
	list, err := s.store.NewsSourcesFor(owner)
	if err != nil {
		return nil
	}
	turkish, names := news.InTurkish(), []string{}
	for _, src := range list {
		if src.Enabled && !turkish[src.URL] {
			names = append(names, src.Name)
		}
	}
	return names
}

// newsAddSource lets an account follow a feed the defaults never had. Both an
// RSS address and a public Telegram channel preview go in here; kind says which.
func (s *Server) newsAddSource(w http.ResponseWriter, r *http.Request) {
	var req store.NewsSource
	if err := decode(w, r, &req, 1<<14); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.Contains(req.URL, "t.me/s/") {
		req.Kind = news.KindTelegram
	}
	if err := news.CheckSourceURL(req.URL); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.AddNewsSource(owner(r), req); err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, store.ErrSourceNameTaken) {
			code = http.StatusConflict
		}
		writeErr(w, code, err)
		return
	}
	// A new source is stored switched on, so say so: echoing the request would
	// report enabled:false purely because the client had no reason to send it.
	req.Enabled = true
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) newsRemoveSource(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name gerekli"))
		return
	}
	if err := s.store.RemoveNewsSource(owner(r), name); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) newsToggleSource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
	}
	if err := decode(w, r, &req, 1<<14); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetNewsSourceEnabled(owner(r), req.Name, req.Enabled); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": req.Name, "enabled": req.Enabled})
}

func (s *Server) newsRefresh(w http.ResponseWriter, r *http.Request) {
	if s.news == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("haber toplayıcı kapalı"))
		return
	}
	added := s.news.Poll(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"added": added})
}

func (s *Server) newsFavorite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID       string `json:"id"`
		Favorite bool   `json:"favorite"`
	}
	if err := decode(w, r, &req, 1<<14); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetNewsFavorite(owner(r), req.ID, req.Favorite); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": req.ID, "favorite": req.Favorite})
}

// newsTrending pools recent headlines and surfaces instruments that came up
// often enough to be worth adding, excluding whatever the watchlist already
// tracks — there is no point suggesting what is already on screen.
func (s *Server) newsTrending(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	days := 7
	if v := q.Get("days"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			days = n
		}
	}
	min := 5
	if v := q.Get("min"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			min = n
		}
	}
	items, err := s.store.News(store.NewsQuery{
		Owner: owner(r),
		Since: time.Now().UTC().AddDate(0, 0, -days),
		Limit: 1000,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	tracked := map[string]bool{}
	if wl, err := s.store.Watchlist(owner(r)); err == nil {
		for _, item := range wl {
			tracked[item.Symbol] = true
		}
	}

	trends := news.Trending(items, min)
	out := make([]news.Trend, 0, len(trends))
	for _, t := range trends {
		if !tracked[t.Symbol] {
			out = append(out, t)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

/* ── drawings ───────────────────────────────────────────────────────────── */

// drawingSpace names which chart the request is about. Empty is the one drawn
// on by hand; the detector writes to its own, so the two can be held side by
// side without either editing the other.
func drawingSpace(r *http.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("space"))
}

func (s *Server) drawingList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	symbol := q.Get("symbol")
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}
	items, err := s.store.Drawings(owner(r), drawingSpace(r), symbol, q.Get("interval"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) drawingPut(w http.ResponseWriter, r *http.Request) {
	var d store.Drawing
	if err := decode(w, r, &d, 1<<20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.PutDrawing(owner(r), drawingSpace(r), d); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// A drawing that carries an alert takes the alert with it when moved.
	s.syncDrawingAlerts(owner(r), d)
	writeJSON(w, http.StatusOK, map[string]string{"id": d.ID})
}

func (s *Server) drawingDelete(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if id := q.Get("id"); id != "" {
		if err := s.store.DeleteDrawing(owner(r), drawingSpace(r), id); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		// An alert on a line that is gone would watch a level nobody can see.
		if n, _ := s.store.DeleteDrawingAlerts(owner(r), id); n > 0 {
			s.alertsChanged()
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	symbol := q.Get("symbol")
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("id veya symbol gerekli"))
		return
	}
	n, err := s.store.ClearDrawings(owner(r), drawingSpace(r), symbol, q.Get("interval"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if gone, _ := s.store.DeleteOrphanAlerts(owner(r)); gone > 0 {
		s.alertsChanged()
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": n})
}

/* ── snapshots ──────────────────────────────────────────────────────────── */

func (s *Server) snapshotList(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.Snapshots(owner(r), strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

type snapshotRequest struct {
	Name     string          `json:"name"`
	Symbol   string          `json:"symbol"`
	Interval string          `json:"interval"`
	Note     string          `json:"note"`
	Tags     []string        `json:"tags"`
	From     string          `json:"from"`
	To       string          `json:"to"`
	Drawings json.RawMessage `json:"drawings"`
	Image    string          `json:"image"` // data: URL or bare base64 PNG
}

func (s *Server) snapshotAdd(w http.ResponseWriter, r *http.Request) {
	var req snapshotRequest
	// A chart picture is the biggest thing this API accepts; 24 MB covers a
	// retina-width PNG with room to spare.
	if err := decode(w, r, &req, 24<<20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("kayda bir isim gerekiyor"))
		return
	}
	png, err := decodePNG(req.Image)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	snap := store.Snapshot{
		Name:     strings.TrimSpace(req.Name),
		Symbol:   req.Symbol,
		Interval: req.Interval,
		Note:     req.Note,
		Tags:     req.Tags,
		Drawings: req.Drawings,
	}
	for _, f := range []struct {
		v   string
		dst *time.Time
	}{{req.From, &snap.From}, {req.To, &snap.To}} {
		if f.v == "" {
			continue
		}
		t, err := parseTime(f.v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		*f.dst = t
	}
	id, err := s.store.AddSnapshot(owner(r), snap, png)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	snap.ID = id
	snap.HasImage = len(png) > 0
	writeJSON(w, http.StatusCreated, snap)
}

func (s *Server) snapshotGet(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	snap, err := s.store.Snapshot(owner(r), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) snapshotImage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	png, err := s.store.SnapshotImage(owner(r), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("Content-Length", strconv.Itoa(len(png)))
	w.Write(png)
}

func (s *Server) snapshotUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var req struct {
		Name string   `json:"name"`
		Note string   `json:"note"`
		Tags []string `json:"tags"`
	}
	if err := decode(w, r, &req, 1<<18); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.UpdateSnapshot(owner(r), id, strings.TrimSpace(req.Name), req.Note, req.Tags); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) snapshotDelete(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.DeleteSnapshot(owner(r), id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

/* ── helpers ────────────────────────────────────────────────────────────── */

var errCrossOrigin = errors.New("başka bir siteden gelen istek reddedildi")

// decode reads a JSON body. It insists on the JSON content type: a foreign
// page can post text/plain without a preflight and still deliver a body that
// parses as JSON, while application/json from another origin needs a CORS
// preflight this server never grants.
func decode(w http.ResponseWriter, r *http.Request, dst any, max int64) error {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return errors.New("geçersiz istek: gövde application/json olmalı")
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, max)).Decode(dst); err != nil {
		return fmt.Errorf("geçersiz istek: %w", err)
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, errors.New("geçersiz id")
	}
	return id, nil
}

// decodePNG accepts either a data: URL as produced by canvas.toDataURL or bare
// base64, and refuses anything that is not actually a PNG.
func decodePNG(s string) ([]byte, error) {
	if s == "" {
		return nil, nil
	}
	if i := strings.Index(s, ","); strings.HasPrefix(s, "data:") && i > 0 {
		if !strings.Contains(s[:i], "image/png") {
			return nil, errors.New("görüntü PNG olmalı")
		}
		s = s[i+1:]
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("görüntü çözümlenemedi: %w", err)
	}
	const sig = "\x89PNG\r\n\x1a\n"
	if len(raw) < len(sig) || string(raw[:len(sig)]) != sig {
		return nil, errors.New("görüntü PNG olmalı")
	}
	return raw, nil
}
