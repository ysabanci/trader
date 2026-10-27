package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"trader/internal/auth"
	"trader/internal/notify"
)

// TestTelegramRoutes: only an admin reads and saves where each kind goes; the
// notifier follows the saved setting with the next message; the test message
// reaches the group whatever the routes say.
func TestTelegramRoutes(t *testing.T) {
	e := newSignupEnv(t)

	var mu sync.Mutex
	var chats []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		chats = append(chats, m["chat_id"].(string))
		mu.Unlock()
	}))
	defer api.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tg := notify.New("t", "42", "-5", api.URL)
	go tg.Run(ctx)
	e.srv.SetTelegram(tg)
	wait := func(n int) []string {
		for i := 0; i < 200; i++ {
			mu.Lock()
			got := len(chats)
			mu.Unlock()
			if got >= n {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		out := chats
		chats = nil
		return out
	}

	w := e.do("GET", "/api/telegram", reqOpts{cookie: e.admin, https: true})
	wantStatus(t, w, http.StatusOK)
	var got struct {
		Private, Group bool
		Routes         notify.Routes
	}
	json.Unmarshal(w.Body.Bytes(), &got)
	if !got.Private || !got.Group || got.Routes[notify.KindSecurity] != (notify.Route{Private: true}) {
		t.Fatalf("başlangıç durumu: %s", w.Body)
	}

	// Security notices to the group only, alerts to nobody.
	body := `{"routes":{"security":{"private":false,"group":true},"alert":{"private":false,"group":false}}}`
	w = e.do("PUT", "/api/telegram", reqOpts{cookie: e.admin, https: true, site: "same-origin", body: body})
	wantStatus(t, w, http.StatusOK)
	tg.Send(notify.KindSecurity, "giriş")
	tg.Send(notify.KindAlert, "alarm")
	tg.Send(notify.KindNews, "haber") // left out of the request: keeps its default
	if c := wait(2); len(c) != 2 || c[0] == c[1] || (c[0] != "-5" && c[1] != "-5") {
		t.Fatalf("kayıtlı ayara göre giden sohbetler: %v", c)
	}

	w = e.do("PUT", "/api/telegram", reqOpts{cookie: e.admin, https: true, site: "same-origin", body: `{"routes":{"spam":{"private":true}}}`})
	wantStatus(t, w, http.StatusBadRequest)

	// The test message goes to both chats, routes or not.
	w = e.do("POST", "/api/alerts/test", reqOpts{cookie: e.admin, https: true, site: "same-origin", body: "{}"})
	wantStatus(t, w, http.StatusOK)
	var res map[string]any
	json.Unmarshal(w.Body.Bytes(), &res)
	if res["telegram"] != true || res["group"] != true {
		t.Fatalf("deneme yanıtı: %v", res)
	}
	if c := wait(2); len(c) != 2 {
		t.Fatalf("deneme %v sohbetine gitti", c)
	}

	// A member neither reads nor changes the service's chats.
	hash, _ := auth.HashPassword(context.Background(), testPassword)
	if _, err := e.st.CreateUser("uye@example.com", hash, e.clock); err != nil {
		t.Fatal(err)
	}
	_, member := e.login(reqOpts{https: true, body: loginBody("uye@example.com", testPassword)})
	if member == nil {
		t.Fatal("üye giriş yapamadı")
	}
	if w := e.do("GET", "/api/telegram", reqOpts{cookie: member, https: true}); w.Code != http.StatusForbidden {
		t.Fatalf("üye ayarı gördü: %d", w.Code)
	}
	if w := e.do("PUT", "/api/telegram", reqOpts{cookie: member, https: true, site: "same-origin", body: body}); w.Code != http.StatusForbidden {
		t.Fatalf("üye ayarı değiştirdi: %d", w.Code)
	}
}
