package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"trader/internal/journal"
	"trader/internal/lang"
	"trader/internal/notify"
)

func amount(v float64) *float64 { return &v }

var aMonday = time.Date(2026, 12, 21, 0, 0, 0, 0, botZone)

func TestWeekMessage(t *testing.T) {
	week := journal.Week{Trades: 12, Wins: 7, Losses: 5, R: 3.4, Scored: 12, PnL: 245.3, Priced: 12,
		Symbols: []journal.Slice{{Key: "binancef:XAUUSDT", Made: 180}, {Key: "yahoo:EURUSD=X", Made: 20}, {Key: "binance:BTCUSDT", Made: -95.2}},
		Hours:   []journal.Slice{{Key: "10", Made: 300}, {Key: "16", Made: -120.5}}}
	before := journal.Week{Trades: 9, Wins: 4, Losses: 5, R: -1.2, Scored: 9, PnL: -80.1, Priced: 9}
	want := `📒 Haftan · 21.12–27.12
12 işlem · kazanma oranı 58%
Net +245.30$ · +3.40R
en iyi sembol XAU +180.00$ · en kötü sembol BTC −95.20$
en çok kaybettiren saat 16:00–17:00 · −120.50$
geçen hafta · −80.10$ · −1.20R · 9 işlem · kazanma oranı 44%`
	got := weekMessage(week, before, aMonday)
	if got != want {
		t.Errorf("mesaj:\n%s\nbeklenen:\n%s", got, want)
	}
	english := `📒 Your week · 21.12–27.12
12 trades · win rate 58%
Net +245.30$ · +3.40R
best symbol XAU +180.00$ · worst symbol BTC −95.20$
hour that lost the most 16:00–17:00 · −120.50$
last week · −80.10$ · −1.20R · 9 trades · win rate 44%`
	if en := lang.Load(lang.English).Say(got); en != english {
		t.Errorf("İngilizcesi:\n%s", en)
	}
	// One trade that lost nothing: no symbol to compare, no hour that lost, no
	// week before; without a P&L the sums are in R.
	small := journal.Week{Trades: 1, Wins: 1, R: 2, Scored: 1, Symbols: []journal.Slice{{Key: "binance:BTCUSDT", Made: 2}}, Hours: []journal.Slice{{Key: "09", Made: 2}}}
	if got := weekMessage(small, journal.Week{}, aMonday); got != "📒 Haftan · 21.12–27.12\n1 işlem · kazanma oranı 100%\nNet +2.00R\ngeçen hafta işlem yoktu" {
		t.Errorf("tek işlem:\n%s", got)
	}
}

// On Sunday from 20:00 to midnight in Istanbul, once, to an account that has a
// chat, closed a trade and did not say no.
func TestTheWeekIsToldOnce(t *testing.T) {
	bot := &fakeBotAPI{sent: map[string][]string{}}
	api := httptest.NewServer(bot)
	defer api.Close()
	e := newAuthEnv(t)
	tg := notify.New("tok", "100", "", api.URL)
	e.srv.SetTelegram(tg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go tg.Run(ctx)
	u, err := e.st.UserByEmail(testEmail)
	if err != nil {
		t.Fatal(err)
	}
	own := u.Owner()
	if err := e.st.LinkTelegram(own, "777", "@kisi", aMonday); err != nil {
		t.Fatal(err)
	}
	sunday := func(h, m int) time.Time {
		return aMonday.AddDate(0, 0, 6).Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	told := func(n int) {
		t.Helper()
		for i := 0; i < 60 && len(bot.to("777")) < n; i++ {
			time.Sleep(20 * time.Millisecond)
		}
		time.Sleep(60 * time.Millisecond)
		if got := bot.to("777"); len(got) != n {
			t.Fatalf("%d mesaj, beklenen %d: %q", len(got), n, got)
		}
	}
	save := func(tr journal.Trade) {
		t.Helper()
		tr.Symbol, tr.Side, tr.EntryPrice, tr.StopPrice, tr.ExitTime = "binance:BTCUSDT", "long", 100, 90, tr.EntryTime.Add(time.Hour)
		if _, err := e.st.SaveJournalTrade(own, tr); err != nil {
			t.Fatal(err)
		}
	}

	e.srv.tellWeeks(sunday(20, 0))
	told(0) // no trade
	save(journal.Trade{Outcome: "target", EntryTime: aMonday.Add(34 * time.Hour), ExitPrice: 120, PnL: amount(50), RiskUSD: amount(25)})
	e.srv.tellWeeks(sunday(19, 59))
	e.srv.tellWeeks(aMonday.AddDate(0, 0, 7)) // midnight: the next week
	e.srv.tellWeeks(aMonday.AddDate(0, 0, 5).Add(21 * time.Hour))
	told(0)
	e.srv.tellWeeks(sunday(23, 40)) // the server was down at eight
	told(1)
	if got := bot.to("777")[0]; !strings.Contains(got, "1 işlem · kazanma oranı 100%") || !strings.Contains(got, "Net +50.00$ · +2.00R") {
		t.Errorf("mesaj: %s", got)
	}
	e.srv.tellWeeks(sunday(23, 45)) // and again, as after a restart: the mark is kept
	told(1)

	// Switched off, the next week says nothing.
	_, cookie := e.login(reqOpts{})
	if w := e.do("PUT", "/api/telegram/weekly", reqOpts{cookie: cookie, site: "same-origin", body: `{"on":false}`}); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"weekly":false`) {
		t.Fatalf("kapatma: %d %s", w.Code, w.Body)
	}
	save(journal.Trade{Outcome: "stop", EntryTime: aMonday.AddDate(0, 0, 8), ExitPrice: 90})
	e.srv.tellWeeks(aMonday.AddDate(0, 0, 13).Add(20 * time.Hour))
	told(1)
}
