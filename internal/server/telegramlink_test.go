package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"trader/internal/notify"
)

// fakeBotAPI stands in for api.telegram.org: it names the bot and records
// what is sent to each chat.
type fakeBotAPI struct {
	mu   sync.Mutex
	sent map[string][]string
}

func (f *fakeBotAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/getMe"):
		w.Write([]byte(`{"ok":true,"result":{"username":"TestBot"}}`))
	case strings.HasSuffix(r.URL.Path, "/sendMessage"):
		var m struct {
			Chat string `json:"chat_id"`
			Text string `json:"text"`
		}
		json.NewDecoder(r.Body).Decode(&m)
		f.mu.Lock()
		f.sent[m.Chat] = append(f.sent[m.Chat], m.Text)
		f.mu.Unlock()
		w.Write([]byte(`{"ok":true,"result":{}}`))
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeBotAPI) to(chat string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.sent[chat]...)
}

// TestAnAccountLinksItsOwnTelegram: an account that is not the
// administrator links its own chat through the bot with a one-time code, its
// messages go there and not to the administrator's chat, and /stop ends it.
func TestAnAccountLinksItsOwnTelegram(t *testing.T) {
	bot := &fakeBotAPI{sent: map[string][]string{}}
	api := httptest.NewServer(bot)
	defer api.Close()
	e := newAuthEnv(t)
	tg := notify.New("tok", "100", "", api.URL)
	e.srv.SetTelegram(tg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go tg.Run(ctx)

	_, cookie := e.login(reqOpts{})
	get := func() map[string]any {
		var got map[string]any
		json.Unmarshal(e.do("GET", "/api/telegram/link", reqOpts{cookie: cookie}).Body.Bytes(), &got)
		return got
	}
	if g := get(); g["available"] != true || g["linked"] != false || g["admin"] != false {
		t.Fatalf("başlangıç: %v", g)
	}

	w := e.do("POST", "/api/telegram/link", reqOpts{cookie: cookie, site: "same-origin"})
	var link struct{ URL string }
	json.Unmarshal(w.Body.Bytes(), &link)
	code, ok := strings.CutPrefix(link.URL, "https://t.me/TestBot?start=")
	if w.Code != http.StatusOK || !ok || len(code) < 20 {
		t.Fatalf("bağlantı: %d %s", w.Code, w.Body)
	}

	if r := e.srv.BotMessage(ctx, notify.Message{Chat: "777", Name: "@kisi", Text: "/start yanlis"}).Text; !strings.Contains(r, "süresi dolmuş") {
		t.Fatalf("yanlış kod: %q", r)
	}
	if r := e.srv.BotMessage(ctx, notify.Message{Chat: "777", Name: "@kisi", Text: "/start " + code}).Text; !strings.Contains(r, "Bağlandı") {
		t.Fatalf("doğru kod: %q", r)
	}
	if r := e.srv.BotMessage(ctx, notify.Message{Chat: "888", Name: "@baska", Text: "/start " + code}).Text; !strings.Contains(r, "süresi dolmuş") {
		t.Fatalf("kod ikinci kez kullanıldı: %q", r)
	}
	if g := get(); g["linked"] != true || g["name"] != "@kisi" {
		t.Fatalf("bağlandıktan sonra: %v", g)
	}

	w = e.do("POST", "/api/alerts/test", reqOpts{cookie: cookie, site: "same-origin"})
	if !strings.Contains(w.Body.String(), `"telegram":true`) {
		t.Fatalf("test bildirimi: %s", w.Body)
	}
	deadline := time.Now().Add(3 * time.Second)
	for len(bot.to("777")) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := bot.to("777"); len(got) != 1 || !strings.Contains(got[0], "bağlandı") {
		t.Fatalf("hesabın sohbeti: %v", got)
	}
	if got := bot.to("100"); len(got) != 0 {
		t.Fatalf("yöneticinin sohbetine gitti: %v", got)
	}

	if r := e.srv.BotMessage(ctx, notify.Message{Chat: "777", Text: "/stop"}).Text; !strings.Contains(r, "kaldırıldı") {
		t.Fatalf("/stop: %q", r)
	}
	if g := get(); g["linked"] != false {
		t.Fatalf("/stop sonrası: %v", g)
	}
	u, _ := e.st.UserByEmail(testEmail)
	if e.srv.Tell(u.Owner(), notify.KindAlert, "x") {
		t.Fatal("bağlantı kalktıktan sonra mesaj gitti")
	}
}
