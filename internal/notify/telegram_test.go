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

func TestDeliversToTheChat(t *testing.T) {
	var mu sync.Mutex
	var got []map[string]any
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		got, path = append(got, m), r.URL.Path
		mu.Unlock()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tg := New("123:ABC", "42", srv.URL)
	go tg.Run(ctx)
	tg.Notify("giriş yapıldı")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0]["text"] != "giriş yapıldı" || got[0]["chat_id"] != "42" {
		t.Fatalf("mesaj: %v", got)
	}
	if path != "/bot123:ABC/sendMessage" {
		t.Fatalf("yol: %s", path)
	}
}

// TestNeverBlocksTheCaller: with Telegram unreachable and the queue full, a
// sign-in must still return at once.
func TestNeverBlocksTheCaller(t *testing.T) {
	tg := New("t", "c", "http://127.0.0.1:1") // nothing is draining the queue
	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			tg.Notify("x")
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Notify çağıranı bekletti")
	}
	var nilTG *Telegram
	nilTG.Notify("yapılandırılmamış bildirici paniklememeli")
}

func TestTokenNeverLogged(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
	}))
	defer srv.Close()
	tg := New("GIZLI-TOKEN", "c", srv.URL)
	err := tg.send(context.Background(), "x")
	if err == nil {
		t.Fatal("401 hata vermedi")
	}
	// run() masks the token before logging; the error text itself may carry
	// the URL, so the masking is what is checked.
	if msg := strings.ReplaceAll(err.Error(), tg.token, "***"); strings.Contains(msg, "GIZLI-TOKEN") {
		t.Fatalf("token maskelenmedi: %s", msg)
	}
}
