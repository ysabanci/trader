package mail

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestResendRequest(t *testing.T) {
	var got map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(200)
	}))
	defer srv.Close()
	r := NewResend("re_KEY", "Trader <no-reply@example.com>", srv.URL)
	if err := r.Send(context.Background(), Message{To: "a@example.com", Subject: "s", Text: "t", HTML: "<p>h</p>"}); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer re_KEY" || got["from"] != "Trader <no-reply@example.com>" || got["subject"] != "s" {
		t.Fatalf("istek: %s %v", auth, got)
	}
	if to, _ := got["to"].([]any); len(to) != 1 || to[0] != "a@example.com" {
		t.Fatalf("alıcı: %v", got["to"])
	}
}

func TestResendErrorIsReported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(422) }))
	defer srv.Close()
	if err := NewResend("k", "f", srv.URL).Send(context.Background(), Message{To: "x"}); err == nil {
		t.Fatal("422 hata sayılmadı")
	}
}

type collect struct {
	mu  sync.Mutex
	got []Message
}

func (c *collect) Send(_ context.Context, m Message) error {
	c.mu.Lock()
	c.got = append(c.got, m)
	c.mu.Unlock()
	return nil
}

func TestQueueDailyCapAndNeverBlocks(t *testing.T) {
	c := &collect{}
	q := NewQueue(c, 3)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go q.Run(ctx)
	for i := 0; i < 3; i++ {
		if err := q.Enqueue(Message{To: "a"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.Enqueue(Message{To: "a"}); !errors.Is(err, ErrCapReached) {
		t.Fatalf("günlük sınır işlemedi: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		n := len(c.got)
		c.mu.Unlock()
		if n == 3 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("kuyruktaki e-postalar gönderilmedi")
}

// TestNamesAreEscaped: the name is whatever the applicant typed.
func TestNamesAreEscaped(t *testing.T) {
	m := Activation("a@example.com", `<script>alert(1)</script>`, "https://trader.example/activate?token=abc")
	if strings.Contains(m.HTML, "<script>") {
		t.Fatal("ad HTML'e kaçışlanmadan girdi")
	}
	if !strings.Contains(m.HTML, "https://trader.example/activate?token=abc") || !strings.Contains(m.Text, "7 gün") {
		t.Fatalf("bağlantı ya da süre eksik:\n%s", m.Text)
	}
	r := PasswordReset("a@example.com", "Ali", "https://trader.example/reset?token=x")
	if !strings.Contains(r.Text, "30 dakika") || r.Subject == "" {
		t.Fatal("sıfırlama e-postası eksik")
	}
}
