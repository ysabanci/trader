package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"trader/internal/instrument"
	"trader/internal/prop"
)

// routeInstrument registers the order-ticket endpoints.
func (s *Server) routeInstrument(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/instrument", s.instrumentSpec)
	mux.HandleFunc("POST /api/instrument/size", s.instrumentSize)
}

// instrumentSpec returns the contract terms inferred for a symbol, plus the
// live rate needed to express its pip value in the account currency.
func (s *Server) instrumentSpec(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if ref == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}
	canon, err := s.feed.Canonical(ref)
	if err != nil {
		canon = ref
	}
	spec := instrument.Infer(canon)

	account := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("currency")))
	if account == "" {
		account = "USD"
	}

	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()
	rate, source := s.quoteRate(ctx, spec.QuoteCurrency, account)

	market, name := prop.Listed(canon)
	writeJSON(w, http.StatusOK, map[string]any{
		"spec": spec,
		// What a firm's list of instruments would have it under (prop.Markets).
		"market": market, "listed": name,
		"accountCurrency": account,
		"quoteToAccount":  rate,
		"rateSource":      source,
	})
}

// quoteRate converts one unit of quote currency into the account currency.
//
// A pip value is earned in the currency the instrument is quoted in, which is
// not always the one the account is measured in. Getting this wrong does not
// produce a slightly wrong position, it produces one wrong by the whole exchange
// rate — for a yen pair, by a factor of about 150.
func (s *Server) quoteRate(ctx context.Context, quote, account string) (float64, string) {
	quote = strings.ToUpper(quote)
	if quote == "" || quote == account {
		return 1, "aynı para birimi"
	}
	// USDT and its siblings are dollar proxies; treating them as anything else
	// would import an exchange rate that does not meaningfully exist.
	for _, stable := range []string{"USDT", "USDC", "FDUSD", "BUSD"} {
		if quote == stable && account == "USD" {
			return 1, "stablecoin ≈ USD"
		}
	}

	// QUOTEACCOUNT quotes how much account currency one unit of quote buys.
	if q, err := s.feed.Quote(ctx, "yahoo:"+quote+account+"=X"); err == nil && q.Price > 0 {
		return q.Price, quote + account
	}
	// Otherwise the inverse pair carries the same information upside down.
	if q, err := s.feed.Quote(ctx, "yahoo:"+account+quote+"=X"); err == nil && q.Price > 0 {
		return 1 / q.Price, "1/" + account + quote
	}
	return 0, "bulunamadı"
}

// instrumentSize answers the ticket's central question: how large may this
// position be, and what does it cost if the stop is hit.
func (s *Server) instrumentSize(w http.ResponseWriter, r *http.Request) {
	var req instrument.SizeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	if req.Spec.Symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("sembol tanımı gerekli"))
		return
	}
	size, err := instrument.Calculate(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, size)
}
