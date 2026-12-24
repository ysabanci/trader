package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestListenHandsOverPrivateMessages: every text from a private chat reaches
// the handler and its reply goes back to that chat — a picture by sendPhoto
// with its caption; a group's message and an empty reply send nothing, and
// an update is never read twice.
func TestListenHandsOverPrivateMessages(t *testing.T) {
	var mu sync.Mutex
	var offsets []int64
	sent := map[string][]string{}
	photos := map[string][]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			var q struct{ Offset int64 }
			json.NewDecoder(r.Body).Decode(&q)
			mu.Lock()
			offsets = append(offsets, q.Offset)
			first := len(offsets) == 1
			mu.Unlock()
			if !first {
				time.Sleep(50 * time.Millisecond)
				w.Write([]byte(`{"ok":true,"result":[]}`))
				return
			}
			w.Write([]byte(`{"ok":true,"result":[
				{"update_id":41,"message":{"text":"/start kod123","chat":{"id":7,"type":"private"},"from":{"username":"kisi"}}},
				{"update_id":42,"message":{"text":"fc btc 5m","chat":{"id":-5,"type":"group"},"from":{"username":"kisi"}}},
				{"update_id":43,"message":{"text":"fc btc 5m","chat":{"id":7,"type":"private"},"from":{"first_name":"Ali"}}},
				{"update_id":44,"message":{"text":"sessiz","chat":{"id":8,"type":"private"},"from":{"first_name":"Ayşe"}}},
				{"update_id":45,"message":{"chat":{"id":8,"type":"private"},"from":{"first_name":"Ayşe"}}}]}`))
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			var m struct {
				Chat string `json:"chat_id"`
				Text string `json:"text"`
			}
			json.NewDecoder(r.Body).Decode(&m)
			mu.Lock()
			sent[m.Chat] = append(sent[m.Chat], m.Text)
			mu.Unlock()
			w.Write([]byte(`{"ok":true,"result":{}}`))
		case strings.HasSuffix(r.URL.Path, "/sendPhoto"):
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("sendPhoto: %v", err)
			}
			f, _, err := r.FormFile("photo")
			if err != nil {
				t.Errorf("sendPhoto foto yok: %v", err)
				return
			}
			data, _ := io.ReadAll(f)
			mu.Lock()
			photos[r.FormValue("chat_id")] = append(photos[r.FormValue("chat_id")], r.FormValue("caption")+"|"+string(data))
			mu.Unlock()
			w.Write([]byte(`{"ok":true,"result":{}}`))
		}
	}))
	defer srv.Close()

	tg := New("tok", "1", "", srv.URL)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var got []Message
	var gmu sync.Mutex
	go tg.Listen(ctx, func(_ context.Context, m Message) Reply {
		gmu.Lock()
		got = append(got, m)
		gmu.Unlock()
		switch m.Text {
		case "fc btc 5m":
			return Reply{Text: "BTCUSDT · 5m", Photo: []byte("PNG")}
		case "sessiz":
			return Reply{}
		}
		return Reply{Text: "yanıt " + m.Text}
	})

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(sent["7"]) + len(photos["7"])
		polls := len(offsets)
		mu.Unlock()
		if n == 2 && polls >= 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	gmu.Lock()
	defer gmu.Unlock()
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 {
		t.Fatalf("iletilenler: %+v", got)
	}
	for _, m := range got {
		if m.Chat == "-5" {
			t.Fatal("grubun mesajı iletildi")
		}
		if m.Chat == "7" && m.Text == "/start kod123" && m.Name != "@kisi" {
			t.Fatalf("ad: %+v", m)
		}
	}
	if len(sent["7"]) != 1 || sent["7"][0] != "yanıt /start kod123" {
		t.Fatalf("7'ye giden metin: %v", sent["7"])
	}
	if len(photos["7"]) != 1 || photos["7"][0] != "BTCUSDT · 5m|PNG" {
		t.Fatalf("7'ye giden resim: %v", photos["7"])
	}
	if len(sent["8"]) != 0 || len(sent["-5"]) != 0 {
		t.Fatalf("8: %v, grup: %v", sent["8"], sent["-5"])
	}
	if len(offsets) < 2 || offsets[0] != 0 || offsets[1] != 46 {
		t.Fatalf("offset: %v", offsets)
	}
}

func TestMenuAndServiceChat(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/setMyCommands") {
			t.Errorf("beklenmeyen çağrı %s", r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	defer srv.Close()
	tg := New("tok", "1", "", srv.URL)
	if err := tg.SetMenu(context.Background(), []MenuCommand{{Command: "fiyat", Description: "Fiyat"}}, "tr"); err != nil {
		t.Fatal(err)
	}
	cmds, _ := body["commands"].([]any)
	if len(cmds) != 1 || cmds[0].(map[string]any)["command"] != "fiyat" {
		t.Fatalf("menü: %v", body)
	}
	if !tg.IsServiceChat("1") || tg.IsServiceChat("2") || tg.IsServiceChat("") {
		t.Fatal("servis sohbeti yanlış tanındı")
	}
	var nilTG *Telegram
	if nilTG.IsServiceChat("1") || nilTG.SetMenu(context.Background(), nil, "") != nil {
		t.Fatal("kurulu olmayan Telegram")
	}
}

func TestCutKeepsWithinTelegramsLimit(t *testing.T) {
	long := strings.Repeat("ğ", captionLimit+10)
	if got := []rune(cut(long, captionLimit)); len(got) != captionLimit || got[len(got)-1] != '…' {
		t.Fatalf("%d karakter", len(got))
	}
	if cut("kısa", 10) != "kısa" {
		t.Fatal("kısa metin değişti")
	}
}
