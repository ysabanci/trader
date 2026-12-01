package market

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestYahooQuoteMeasuresFromYesterday: the change is measured from the
// previous session's close. Yahoo's chartPreviousClose is the close before the
// range's first bar, so the quote must ask for one day; NVDA on 1 Dec 2026
// answered 152.55 for one day and 165.05, a week back, for five.
func TestYahooQuoteMeasuresFromYesterday(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Query().Get("range")
		w.Write([]byte(`{"chart":{"result":[{"meta":{"regularMarketPrice":157.43,"chartPreviousClose":152.55,
			"regularMarketDayHigh":158.2,"regularMarketDayLow":153.1,"regularMarketTime":1764600000},
			"timestamp":[1764595800],"indicators":{"quote":[{"open":[153.9],"close":[157.43]}]}}],"error":null}}`))
	}))
	defer srv.Close()
	y := NewYahoo(srv.Client())
	y.base = srv.URL

	q, err := y.Quote(context.Background(), "NVDA")
	if err != nil {
		t.Fatal(err)
	}
	if asked != "1d" {
		t.Fatalf("range=%q istendi, 1d olmalı", asked)
	}
	if q.PrevClose != 152.55 || q.Open != 153.9 || q.Price != 157.43 {
		t.Fatalf("önceki kapanış %v (152.55), açılış %v (153.9), fiyat %v", q.PrevClose, q.Open, q.Price)
	}
}

// TestYahooQuoteWithoutABarOpensAtTheReference: a day with no bar yet (a
// session that has not opened) has no open; the reference stands in.
func TestYahooQuoteWithoutABarOpensAtTheReference(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"chart":{"result":[{"meta":{"regularMarketPrice":1.0865,"chartPreviousClose":1.0887},
			"indicators":{"quote":[{}]}}],"error":null}}`))
	}))
	defer srv.Close()
	y := NewYahoo(srv.Client())
	y.base = srv.URL

	q, err := y.Quote(context.Background(), "EURUSD=X")
	if err != nil {
		t.Fatal(err)
	}
	if q.Open != 1.0887 || q.PrevClose != 1.0887 {
		t.Fatalf("açılış %v, önceki kapanış %v; ikisi de 1.0887 olmalı", q.Open, q.PrevClose)
	}
}
