package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"trader/internal/store"
)

// The Journal page's settings: the account it is measured against, the rules
// it is held to, and the lists its columns choose from. The lists start with
// words any way of trading knows; the names of a method are added from its set on
// the page (web/booksets.js).
const bookSettingsKey = "book.settings"

// BookSettings is the Ayarlar sheet.
type BookSettings struct {
	StartBalance float64 `json:"startBalance"`
	RiskTarget   float64 `json:"riskTarget"`   // share of the balance per trade, 0.01 = 1%
	DailyLimit   float64 `json:"dailyLimit"`   // of the start balance
	MaxDrawdown  float64 `json:"maxDrawdown"`  // from the peak
	ProfitTarget float64 `json:"profitTarget"` // of the start balance
	BreakevenR   float64 `json:"breakevenR"`   // |R| within this is a breakeven
	// PricelessCostR is what a backtest row without prices, or on a symbol
	// with no cost set, pays in R.
	PricelessCostR float64 `json:"pricelessCostR"`
	// Lists are the drop-downs: Parite, Seans, Setup, Hesap, Duygu, Giriş TF,
	// Kural sürümü. Yön, Üst zaman yönü and Evet/Hayır are fixed: the
	// arithmetic reads them.
	Lists map[string][]string `json:"lists"`
	// Costs are spread plus commission per symbol, in price, open and close
	// together: what a backtest's net R subtracts.
	Costs map[string]float64 `json:"costs"`
}

func defaultBookSettings() BookSettings {
	return BookSettings{
		StartBalance: 10000, RiskTarget: 0.01, DailyLimit: 0.05, MaxDrawdown: 0.10, ProfitTarget: 0.08, BreakevenR: 0.1, PricelessCostR: 0.05,
		Lists: map[string][]string{
			"symbol":  {"XAUUSD", "EURUSD", "GBPUSD", "BTCUSD", "NAS100", "US30", "DOGEUSD"},
			"session": {"Asya", "Londra", "New York", "Seans dışı"},
			"setup":   {"Kırılım", "Geri çekilme", "Trend devamı", "Dönüş", "Yatay piyasa", "Haber", "Diğer"},
			"account": {"Kişisel", "Challenge Faz 1", "Challenge Faz 2", "Funded"}, // a demo's trades come on their own
			"emotion": {"Sakin", "Odaklı", "FOMO", "İntikam", "Yorgun", "Aşırı güven", "Kararsız"},
			"tf":      {"1m", "3m", "5m", "15m", "1h", "4h"},
			"version": {"v1", "v2", "v3"},
		},
		Costs: map[string]float64{
			"XAUUSD": 0.35, "EURUSD": 0.00012, "GBPUSD": 0.00015, "BTCUSD": 20, "NAS100": 1.5, "US30": 3,
		},
	}
}

var bookListNames = []string{"symbol", "session", "setup", "account", "emotion", "tf", "version"}

func (b *BookSettings) validate() error {
	in := func(v, lo, hi float64) bool { return v >= lo && v <= hi }
	if !in(b.StartBalance, 1, 1e9) {
		return errors.New("başlangıç bakiyesi 1 ile 1 milyar arasında olmalı")
	}
	if !in(b.RiskTarget, 0, 1) || !in(b.DailyLimit, 0, 1) || !in(b.MaxDrawdown, 0, 1) || !in(b.ProfitTarget, 0, 10) {
		return errors.New("oranlar 0 ile 1 arasında yazılır (1% = 0.01)")
	}
	if !in(b.BreakevenR, 0, 5) {
		return errors.New("breakeven eşiği 0 ile 5R arasında olmalı")
	}
	if !in(b.PricelessCostR, 0, 5) {
		return errors.New("fiyatsız işlem maliyeti 0 ile 5R arasında olmalı")
	}
	lists := map[string][]string{}
	for _, name := range bookListNames {
		var keep []string
		seen := map[string]bool{}
		for _, v := range b.Lists[name] {
			v = strings.TrimSpace(v)
			if v == "" || seen[v] {
				continue
			}
			if len([]rune(v)) > 60 {
				return fmt.Errorf("liste değeri en fazla 60 karakter: %q", v)
			}
			seen[v] = true
			keep = append(keep, v)
		}
		if len(keep) > 80 {
			return errors.New("bir listede en fazla 80 seçenek olur")
		}
		lists[name] = keep
	}
	b.Lists = lists
	costs := map[string]float64{}
	for k, v := range b.Costs {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if !in(v, 0, 1e6) || len(k) > 40 || len(costs) >= 60 {
			return errors.New("sembol maliyetleri geçersiz")
		}
		costs[k] = v
	}
	b.Costs = costs
	return nil
}

func (s *Server) routeBook(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/book/settings", s.bookSettingsGet)
	mux.HandleFunc("POST /api/book/settings", s.bookSettingsSet)
	mux.HandleFunc("POST /api/book/import", s.bookImport)
	mux.HandleFunc("GET /api/book/export", s.bookExport)
}

func (s *Server) bookSettingsGet(w http.ResponseWriter, r *http.Request) {
	b := defaultBookSettings()
	if err := s.store.Pref(owner(r), bookSettingsKey, &b); err != nil && !errors.Is(err, store.ErrNoPref) {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) bookSettingsSet(w http.ResponseWriter, r *http.Request) {
	// A figure the request leaves out keeps its default rather than becoming
	// zero — a page from before a setting existed does not send it. The lists
	// and costs are taken whole as sent: a cost deleted stays deleted.
	b := defaultBookSettings()
	b.Lists, b.Costs = nil, nil
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&b); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	if err := b.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetPref(owner(r), bookSettingsKey, b, time.Now()); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}
