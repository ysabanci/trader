package server

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"trader/internal/bot"
	"trader/internal/feed"
	"trader/internal/journal"
	"trader/internal/lang"
	"trader/internal/market"
	"trader/internal/notify"
	"trader/internal/store"
)

// newBotEnv is a server with Telegram set up — chat 100 is the service's own —
// whose bot is driven directly; nothing is sent anywhere.
func newBotEnv(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "bot.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	providers := []market.Provider{
		&stubProvider{name: "binance"},
		&catchAll{stubProvider{name: "yahoo", ivs: []market.Interval{market.Day1}}},
	}
	var web fs.FS = fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>panel</h1>")}}
	srv := New(feed.New(market.NewRegistryWith(providers...), st), st, web, "127.0.0.1:8711")
	srv.SetSoleOwner("local")
	srv.SetTelegram(notify.New("tok", "100", "", "http://127.0.0.1:1"))
	return srv, st
}

func botSay(srv *Server, chat, text string) notify.Reply {
	return srv.BotMessage(context.Background(), notify.Message{Chat: chat, Name: "@kisi", Text: text})
}

func TestBotReadsSymbolsAsPeopleTypeThem(t *testing.T) {
	srv, _ := newBotEnv(t)
	for in, want := range map[string][2]string{
		"btc":             {"binance:BTCUSDT", "BTCUSDT"},
		"BTCUSDT":         {"binance:BTCUSDT", "BTCUSDT"},
		"xauusd":          {"binancef:XAUUSDT", "XAUUSD"},
		"altın":           {"binancef:XAUUSDT", "XAUUSD"},
		"us500":           {"hl:SP500", "US500"},
		"eurusd":          {"yahoo:EURUSD=X", "EURUSD"},
		"binance:ETHUSDT": {"binance:ETHUSDT", "ETHUSDT"},
		"Binance:ethusdt": {"binance:ETHUSDT", "ETHUSDT"},
		"nasdaq":          {"hl:XYZ100", "NAS100"},
	} {
		got, err := srv.resolveBotSymbol(in)
		if err != nil || got.ref != want[0] || got.name != want[1] {
			t.Errorf("%q → %+v %v, istenen %v", in, got, err, want)
		}
	}
	var u bot.UsageError
	if _, err := srv.resolveBotSymbol("foo:bar"); !errors.As(err, &u) || !strings.Contains(u.Text, "bulunamadı") {
		t.Errorf("bilinmeyen sağlayıcı: %v", err)
	}
}

func TestBotDigitsFollowThePrice(t *testing.T) {
	for _, c := range []struct {
		ref   string
		price float64
		want  int
	}{
		{"binance:BTCUSDT", 89920, 2},
		{"binance:XRPUSDT", 2.13, 4},
		{"binance:DOGEUSDT", 0.38, 5},
		{"binance:PEPEUSDT", 0.0000123, 8},
		{"yahoo:EURUSD=X", 1.098, 5},
	} {
		if got := botDigits(c.ref, c.price); got != c.want {
			t.Errorf("%s %v → %d, istenen %d", c.ref, c.price, got, c.want)
		}
	}
}

// "fc btc 5m" is a picture of the chart; "f btc" the price in words.
func TestBotChartAndPrice(t *testing.T) {
	srv, _ := newBotEnv(t)
	r := botSay(srv, "5", "fc btc 5m")
	if r.Photo == nil || !strings.HasPrefix(r.Text, "BTCUSDT · 5m · ") {
		t.Fatalf("grafik: %q, %d bayt", r.Text, len(r.Photo))
	}
	if _, err := png.Decode(bytes.NewReader(r.Photo)); err != nil {
		t.Fatalf("PNG değil: %v", err)
	}
	if r := botSay(srv, "6", "/grafik 1h eth"); r.Photo == nil || !strings.HasPrefix(r.Text, "ETHUSDT · 1h") {
		t.Fatalf("periyot önce: %q", r.Text)
	}
	if r := botSay(srv, "7", "fc"); r.Photo != nil || !strings.Contains(r.Text, "Hangi sembol?") || !strings.Contains(r.Text, "Örnek: fc btc 5m") {
		t.Fatalf("sembolsüz: %q", r.Text)
	}
	p := botSay(srv, "8", "f btc 4h").Text
	for _, want := range []string{"BTCUSDT  100.50", "Gün: A 100.00", "4h mum: A 100.00", "Binance · "} {
		if !strings.Contains(p, want) {
			t.Errorf("fiyatta %q yok:\n%s", want, p)
		}
	}
}

// What belongs to an account is read only for the account the chat is
// linked to; the service's own chat speaks for the administrator.
func TestBotAccountCommands(t *testing.T) {
	srv, st := newBotEnv(t)
	for _, text := range []string{"alarmlar", "poz", "islemler"} {
		if r := botSay(srv, "6", text); !strings.Contains(r.Text, "Telegram'ı bağla") {
			t.Fatalf("bağsız %s: %q", text, r.Text)
		}
	}
	if r := botSay(srv, "6", "durum"); !strings.Contains(r.Text, "bağlı değil") {
		t.Fatalf("bağsız durum: %q", r.Text)
	}

	if err := st.LinkTelegram("user:9", "5", "@kisi", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlert(store.Alert{Owner: "user:9", Symbol: "binance:BTCUSDT", Kind: store.AlertPrice, Cond: store.CondUp, Price: 91000, Mode: store.ModeEvery, Close: "15m", Note: "kırılım", Active: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlert(store.Alert{Owner: "user:8", Symbol: "binance:ETHUSDT", Kind: store.AlertPrice, Cond: store.CondCross, Price: 3000, Active: true}); err != nil {
		t.Fatal(err)
	}
	a := botSay(srv, "5", "a").Text
	if !strings.Contains(a, "1 kurulu alarm") || !strings.Contains(a, "BTCUSDT — 91,000.00 üstüne çıkarsa · 15m kapanışı · her seferinde · “kırılım”") || strings.Contains(a, "ETHUSDT") {
		t.Fatalf("alarmlar:\n%s", a)
	}
	if r := botSay(srv, "5", "pozisyonlar"); !strings.Contains(r.Text, "demo hesabın yok") {
		t.Fatalf("poz: %q", r.Text)
	}
	if r := botSay(srv, "5", "İŞLEMLER"); !strings.Contains(r.Text, "Günlüğünde işlem yok") {
		t.Fatalf("işlemler: %q", r.Text)
	}

	// The service's chat is the administrator's — here the sole owner's.
	if r := botSay(srv, "100", "durum"); !strings.Contains(r.Text, "hesabına bağlı") {
		t.Fatalf("servis sohbeti: %q", r.Text)
	}

	if r := botSay(srv, "5", "stop"); !strings.Contains(r.Text, "kaldırıldı") {
		t.Fatalf("stop: %q", r.Text)
	}
	if r := botSay(srv, "5", "alarmlar"); !strings.Contains(r.Text, "Telegram'ı bağla") {
		t.Fatalf("stop sonrası: %q", r.Text)
	}
}

// The list says of a trade what the Journal says: the R its money makes, commission in,
// its K/Z where it has no R, and nothing of the backtests.
func TestBotTradesAsTheJournalHasThem(t *testing.T) {
	srv, st := newBotEnv(t)
	if err := st.LinkTelegram("user:9", "5", "@kisi", time.Now()); err != nil {
		t.Fatal(err)
	}
	usd := func(v float64) *float64 { return &v }
	day := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	for i, tr := range []journal.Trade{
		{StopPrice: 95, ExitPrice: 110, Outcome: "target", PnL: usd(198), RiskUSD: usd(100)}, // 2R by the price, two dollars of commission
		{StopPrice: 95, ExitPrice: 95, Outcome: "stop", PnL: usd(-102), RiskUSD: usd(100)},
		{StopPrice: 95, ExitPrice: 100, Outcome: "manual", PnL: usd(-2), RiskUSD: usd(100)}, // within the breakeven
		{ExitPrice: 98, Outcome: "manual", PnL: usd(-12.4)},                                 // no stop, so no R
		{StopPrice: 95, Outcome: "open"},
		{StopPrice: 95, ExitPrice: 130, Outcome: "target", Book: journal.BookBacktest},
		{Symbol: "XAUUSD", Side: "short", ExitPrice: 99, Outcome: "manual"}, // by hand: no venue, no stop and no K/Z
	} {
		if tr.EntryPrice = 100; tr.Symbol == "" {
			tr.Symbol, tr.Side = "binance:BTCUSDT", "long"
		}
		if tr.EntryTime = day.Add(time.Duration(i) * time.Hour); tr.Outcome != "open" {
			tr.ExitTime = tr.EntryTime.Add(24 * time.Hour)
		}
		if _, err := st.SaveJournalTrade("user:9", tr); err != nil {
			t.Fatal(i, err)
		}
	}
	want := "Son 6 işlem" +
		"\n30.12 · XAUUSD short · — (elle)" +
		"\n30.12 · BTCUSDT long · −12.40$ (elle)" +
		"\n30.12 · BTCUSDT long · −0.02R (elle)" +
		"\n30.12 · BTCUSDT long · −1.02R (stop)" +
		"\n30.12 · BTCUSDT long · +1.98R (hedef)" +
		"\n29.12 · BTCUSDT long · açık" +
		"\n\nSon 6 işlemde 5 kapalı · kazanma oranı 50% · toplam +0.94R · 2 işlem R'siz"
	if got := botSay(srv, "5", "islemler").Text; got != want {
		t.Errorf("işlemler:\n%s\n\nbeklenen:\n%s", got, want)
	}
	srv.setAccountLang("user:9", lang.English)
	if got := botSay(srv, "5", "trades").Text; !strings.Contains(got, "Last 6 trades: 5 closed · win rate 50% · total +0.94R · 2 trades without R") || !strings.Contains(got, "−12.40$ (manual)") || !strings.Contains(got, "— (manual)") {
		t.Errorf("İngilizce:\n%s", got)
	}
}

func TestBotHelpAndStart(t *testing.T) {
	srv, _ := newBotEnv(t)
	h := botSay(srv, "5", "/start").Text
	for _, want := range []string{"Merhaba", "/grafik <sembol> [periyot]", "kısa: fc", "/alarmlar", "Telegram'ı bağla"} {
		if !strings.Contains(h, want) {
			t.Errorf("karşılamada %q yok:\n%s", want, h)
		}
	}
	if r := botSay(srv, "5", "yardım"); !strings.Contains(r.Text, "/fiyat") {
		t.Fatalf("yardım: %q", r.Text)
	}
	if r := botSay(srv, "5", "selam"); !strings.Contains(r.Text, "/yardim") {
		t.Fatalf("bilinmeyen: %q", r.Text)
	}
	menu := srv.bot.Menu("tr")
	if len(menu) == 0 || menu[0].Command != "grafik" {
		t.Fatalf("menü: %+v", menu)
	}
	for _, m := range menu {
		if m.Command == "start" {
			t.Fatal("start menüde")
		}
	}
}

// The bot answers in the language of the account a chat is linked to, or of the
// sender's Telegram when it is linked to none; and takes the English names of
// its commands from anybody.
func TestBotAnswersInEnglish(t *testing.T) {
	srv, st := newBotEnv(t)
	turkish := regexp.MustCompile(`[çğıöşüÇĞİÖŞÜ]|\b(alarm|yok|mum|fiyat|bakiye|hedef|elle|kurulu|sembol|periyot)\b`)
	say := func(chat, text string) string {
		r := srv.BotMessage(context.Background(), notify.Message{Chat: chat, Name: "@someone", Text: text, Lang: "en-US"}).Text
		if rest := strings.ReplaceAll(r, "kırılım", ""); r == "" || turkish.MatchString(rest) {
			t.Errorf("%s: %q", text, r)
		}
		return r
	}
	for i, text := range []string{"/start", "help", "/chart", "/chart btc 5m", "/price btc 4h", "/price foo:bar", "nosuchcommand", "alerts", "account", "/start nosuchcode"} {
		say("7"+string(rune('a'+i)), text)
	}
	if h := say("8", "/help"); !strings.Contains(h, "/chart <symbol> [timeframe]") || !strings.Contains(h, "/alerts") || strings.Contains(h, "/grafik") || strings.Contains(h, "gunluk") {
		t.Errorf("yardım:\n%s", h)
	}

	if err := st.LinkTelegram("user:9", "5", "@someone", time.Now()); err != nil {
		t.Fatal(err)
	}
	srv.setAccountLang("user:9", lang.English)
	for _, a := range []store.Alert{
		{Owner: "user:9", Symbol: "binance:BTCUSDT", Kind: store.AlertPrice, Cond: store.CondUp, Price: 91000, Mode: store.ModeEvery, Close: "15m", Note: "kırılım", Active: true},
		{Owner: "user:9", Symbol: "binance:ETHUSDT", Kind: store.AlertPrice, Cond: store.CondCross, Price: 3000, Active: true},
	} {
		if _, err := st.AddAlert(a); err != nil {
			t.Fatal(err)
		}
	}
	entry := time.Now().Add(-3 * time.Hour)
	if _, err := st.SaveJournalTrade("user:9", journal.Trade{Symbol: "BTCUSDT", Side: "long", EntryTime: entry, EntryPrice: 100, StopPrice: 95, TargetPrice: 110, ExitTime: entry.Add(time.Hour), ExitPrice: 110, Outcome: "target"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	if a := say("5", "alerts"); !strings.Contains(a, "BTCUSDT") || !strings.Contains(a, "91,000.00") || !strings.Contains(a, "“kırılım”") {
		t.Errorf("alarmlar:\n%s", a)
	}
	say("5", "trades")
	say("5", "positions")
	if got := srv.bot.Menu("en"); got[0].Command != "chart" || turkish.MatchString(got[0].Description) {
		t.Errorf("menü: %+v", got)
	}
	if r := say("5", "/disconnect"); !strings.Contains(r, "no longer") {
		t.Errorf("ayırma: %q", r)
	}
}
