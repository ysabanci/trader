package server

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"trader/internal/bot"
	"trader/internal/feed"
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
	menu := srv.bot.Menu()
	if len(menu) == 0 || menu[0].Command != "grafik" {
		t.Fatalf("menü: %+v", menu)
	}
	for _, m := range menu {
		if m.Command == "start" {
			t.Fatal("start menüde")
		}
	}
}
