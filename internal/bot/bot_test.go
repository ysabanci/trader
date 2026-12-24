package bot

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"trader/internal/market"
)

func echoBot() (*Bot, *[]Call) {
	var calls []Call
	b := New()
	b.LinkHint = "Panelde Alarmlar → Telegram'ı bağla."
	b.Logf = func(string, ...any) {}
	b.Add(Command{Name: "fiyat", Aliases: []string{"f"}, Usage: "<sembol>", Help: "Fiyat", Example: "f btc",
		Run: func(_ context.Context, c Call) (Reply, error) {
			calls = append(calls, c)
			if len(c.Args) == 0 {
				return Reply{}, Usagef("Hangi sembol?")
			}
			return Reply{Text: "ok " + strings.Join(c.Args, " ")}, nil
		}})
	b.Add(Command{Name: "islemler", Aliases: []string{"i"}, Help: "İşlemler", Account: true,
		Run: func(_ context.Context, c Call) (Reply, error) { return Reply{Text: "işlemler " + c.Owner}, nil }})
	b.Add(Command{Name: "bozuk", Help: "Hep hata", Hidden: true,
		Run: func(context.Context, Call) (Reply, error) {
			return Reply{}, errors.New("borsa yanıt vermedi: token=gizli")
		}})
	return b, &calls
}

func TestCommandsAreReadAsTradersWriteThem(t *testing.T) {
	b, calls := echoBot()
	for _, text := range []string{"f btc", "/f btc", "F BTC", "/fiyat@SaboxbtBot btc", "  fiyat   btc  ", "FİYAT btc"} {
		if r := b.Handle(context.Background(), Msg{Chat: text, Text: text}); !strings.HasPrefix(r.Text, "ok ") {
			t.Errorf("%q → %q", text, r.Text)
		}
	}
	if len(*calls) != 6 {
		t.Fatalf("%d çağrı", len(*calls))
	}
	if got := (*calls)[2].Args; len(got) != 1 || got[0] != "BTC" {
		t.Errorf("argümanlar yazıldığı gibi kalmalı: %q", got)
	}
	for _, text := range []string{"İŞLEMLER", "işlemler", "Islemler", "/i"} {
		if r := b.Handle(context.Background(), Msg{Chat: "x" + text, Owner: "user:2", Text: text}); r.Text != "işlemler user:2" {
			t.Errorf("%q → %q", text, r.Text)
		}
	}
}

func TestUnknownEmptyAndUsage(t *testing.T) {
	b, _ := echoBot()
	ctx := context.Background()
	if r := b.Handle(ctx, Msg{Chat: "1", Text: "merhaba dünya"}); !strings.Contains(r.Text, "“merhaba” diye bir komut yok") || !strings.Contains(r.Text, "/yardim") {
		t.Errorf("bilinmeyen: %q", r.Text)
	}
	if r := b.Handle(ctx, Msg{Chat: "1", Text: "   "}); r.Text != "" {
		t.Errorf("boş mesaja yanıt: %q", r.Text)
	}
	r := b.Handle(ctx, Msg{Chat: "2", Text: "f"})
	if !strings.Contains(r.Text, "Hangi sembol?") || !strings.Contains(r.Text, "Kullanım: /fiyat <sembol>") || !strings.Contains(r.Text, "Örnek: f btc") {
		t.Errorf("kullanım: %q", r.Text)
	}
}

// A command's own failure is logged, never shown: it can carry an
// exchange's answer or anything else not meant for a stranger.
func TestFailureIsNotShown(t *testing.T) {
	b, _ := echoBot()
	var logged string
	b.Logf = func(f string, a ...any) { logged = f }
	r := b.Handle(context.Background(), Msg{Chat: "1", Text: "bozuk"})
	if strings.Contains(r.Text, "token") || !strings.Contains(r.Text, "yeniden dene") || logged == "" {
		t.Errorf("yanıt %q, kayıt %q", r.Text, logged)
	}
}

func TestAccountCommandsNeedALinkedChat(t *testing.T) {
	b, _ := echoBot()
	r := b.Handle(context.Background(), Msg{Chat: "1", Text: "islemler"})
	if !strings.Contains(r.Text, "hesaba bağlı") || !strings.Contains(r.Text, "Telegram'ı bağla") {
		t.Errorf("%q", r.Text)
	}
}

func TestRateLimitAnswersOnceThenKeepsQuiet(t *testing.T) {
	l := newLimiter(3, 4*time.Second)
	now := time.Unix(1000, 0)
	var got []verdict
	for range 6 {
		got = append(got, l.take("c", 1, now))
	}
	want := []verdict{allowed, allowed, allowed, warned, refused, refused}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%v, istenen %v", got, want)
		}
	}
	if v := l.take("başka", 1, now); v != allowed {
		t.Fatal("bir sohbetin sınırı ötekini etkiledi")
	}
	if v := l.take("c", 1, now.Add(4*time.Second)); v != allowed {
		t.Fatal("dolan kova yeniden izin vermedi")
	}
	if v := l.take("c", 2, now.Add(5*time.Second)); v != warned {
		t.Fatal("pahalı komut az jetonla geçti ya da uyarı yeniden verilmedi")
	}
}

func TestHelpAndMenu(t *testing.T) {
	b, _ := echoBot()
	h := b.Help(false, "tr")
	for _, want := range []string{"/fiyat <sembol> — Fiyat (kısa: f)", "ör. f btc", "Hesabınla:", "/islemler — İşlemler (kısa: i)", "Telegram'ı bağla"} {
		if !strings.Contains(h, want) {
			t.Errorf("yardımda %q yok:\n%s", want, h)
		}
	}
	if strings.Contains(h, "bozuk") {
		t.Error("gizli komut yardımda")
	}
	if strings.Contains(b.Help(true, "tr"), "Telegram'ı bağla") {
		t.Error("bağlı sohbete bağlama ipucu verildi")
	}
	m := b.Menu("tr")
	if len(m) != 2 || m[0].Command != "fiyat" || m[1].Command != "islemler" {
		t.Errorf("menü %+v", m)
	}
}

func TestAddRefusesClashesAndBadNames(t *testing.T) {
	for _, c := range []Command{
		{Name: "f", Run: func(context.Context, Call) (Reply, error) { return Reply{}, nil }},
		{Name: "Fiyat2", Run: func(context.Context, Call) (Reply, error) { return Reply{}, nil }},
		{Name: "yeni"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%q kabul edildi", c.Name)
				}
			}()
			b, _ := echoBot()
			b.Add(c)
		}()
	}
}

func TestFold(t *testing.T) {
	for in, want := range map[string]string{"İŞLEMLER": "islemler", "Yardım": "yardim", "ÇÖĞÜ": "cogu", "BTCUSDT": "btcusdt", "altın": "altin"} {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, istenen %q", in, got, want)
		}
	}
}

func TestParseInterval(t *testing.T) {
	ok := map[string]market.Interval{
		"5m": market.Min5, "5dk": market.Min5, "15": market.Min15, "1h": market.Hour1, "60": market.Hour1,
		"4s": market.Hour4, "4SA": market.Hour4, "240": market.Hour4, "1d": market.Day1, "1g": market.Day1,
		"d": market.Day1, "G": market.Day1, "1w": market.Week1, "w": market.Week1, "1m": market.Min1, "30M": market.Min30,
	}
	for in, want := range ok {
		if got, good := ParseInterval(in); !good || got != want {
			t.Errorf("ParseInterval(%q) = %q %v, istenen %q", in, got, good, want)
		}
	}
	for _, in := range []string{"", "btc", "2h", "3m", "0m", "1h4", "eth5m", "-5m", "sol"} {
		if got, good := ParseInterval(in); good {
			t.Errorf("ParseInterval(%q) = %q kabul edildi", in, got)
		}
	}
}

func TestSplitSymbolInterval(t *testing.T) {
	for _, c := range []struct {
		args []string
		sym  string
		iv   market.Interval
	}{
		{[]string{"btc", "5m"}, "btc", market.Min5},
		{[]string{"5m", "btc"}, "btc", market.Min5},
		{[]string{"eth"}, "eth", ""},
		{[]string{"btc", "usdt", "1h"}, "btcusdt", market.Hour1},
	} {
		sym, iv, err := SplitSymbolInterval(c.args)
		if err != nil || sym != c.sym || iv != c.iv {
			t.Errorf("%q → %q %q %v", c.args, sym, iv, err)
		}
	}
	for _, args := range [][]string{nil, {"5m"}, {"a", "b", "c"}} {
		var u UsageError
		if _, _, err := SplitSymbolInterval(args); !errors.As(err, &u) {
			t.Errorf("%q: kullanım hatası beklenirdi, %v", args, err)
		}
	}
}
