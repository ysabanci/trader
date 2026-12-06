package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestListenHandsOverPrivateCommands: /start and /stop from a private chat
// reach the handler with what followed them, and its reply goes back to that
// chat; a group's command is ignored, other text is answered with what the
// bot is for, and an update is never read twice.
func TestListenHandsOverPrivateCommands(t *testing.T) {
	var mu sync.Mutex
	var offsets []int64
	sent := map[string][]string{}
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
				{"update_id":42,"message":{"text":"/start grupkod","chat":{"id":-5,"type":"group"},"from":{"username":"kisi"}}},
				{"update_id":43,"message":{"text":"merhaba","chat":{"id":7,"type":"private"},"from":{"first_name":"Ali"}}},
				{"update_id":44,"message":{"text":"/stop@TestBot","chat":{"id":8,"type":"private"},"from":{"first_name":"Ayşe"}}}]}`))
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
		}
	}))
	defer srv.Close()

	tg := New("tok", "1", "", srv.URL)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go tg.Run(ctx)
	var got []Command
	var gmu sync.Mutex
	go tg.Listen(ctx, func(c Command) string {
		gmu.Lock()
		got = append(got, c)
		gmu.Unlock()
		return "yanıt " + c.Verb
	})

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(sent["7"]) + len(sent["8"])
		polls := len(offsets)
		mu.Unlock()
		if n == 3 && polls >= 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	gmu.Lock()
	defer gmu.Unlock()
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0] != (Command{Chat: "7", Name: "@kisi", Verb: "start", Arg: "kod123"}) ||
		got[1] != (Command{Chat: "8", Name: "Ayşe", Verb: "stop"}) {
		t.Fatalf("komutlar: %+v", got)
	}
	if len(sent["7"]) != 2 || sent["7"][0] != "yanıt start" || !strings.Contains(sent["7"][1], "bildirimlerini gönderir") {
		t.Fatalf("7'ye gidenler: %v", sent["7"])
	}
	if len(sent["8"]) != 1 || len(sent["-5"]) != 0 {
		t.Fatalf("8: %v, grup: %v", sent["8"], sent["-5"])
	}
	if len(offsets) < 2 || offsets[0] != 0 || offsets[1] != 45 {
		t.Fatalf("offset: %v", offsets)
	}
}
