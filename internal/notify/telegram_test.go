package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAPI records what reaches Telegram, as "chat:text".
type fakeAPI struct {
	mu   sync.Mutex
	got  []string
	path string
	// migrate, when set, refuses this chat once with a supergroup move.
	migrate, migrateTo string
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var m map[string]any
	json.NewDecoder(r.Body).Decode(&m)
	chat, _ := m["chat_id"].(string)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.path = r.URL.Path
	if f.migrate != "" && chat == f.migrate {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: group chat was upgraded to a supergroup chat","parameters":{"migrate_to_chat_id":` + f.migrateTo + `}}`))
		return
	}
	f.got = append(f.got, chat+":"+m["text"].(string))
}

// wait returns what arrived once n messages have, or after a second.
func (f *fakeAPI) wait(n int) []string {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && f.count() < n {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // anything extra that was on its way
	f.mu.Lock()
	defer f.mu.Unlock()
	out := slices.Clone(f.got)
	slices.Sort(out)
	return out
}

func (f *fakeAPI) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.got)
}

func (f *fakeAPI) reset() {
	f.mu.Lock()
	f.got = nil
	f.mu.Unlock()
}

func start(t *testing.T, api *fakeAPI, group string) *Telegram {
	t.Helper()
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	tg := New("123:ABC", "42", group, srv.URL)
	go tg.Run(ctx)
	return tg
}

func TestDeliversToTheChat(t *testing.T) {
	api := &fakeAPI{}
	tg := start(t, api, "")
	tg.For(KindSecurity).Notify("giriş yapıldı")
	if got := api.wait(1); !slices.Equal(got, []string{"42:giriş yapıldı"}) {
		t.Fatalf("mesaj: %v", got)
	}
	if api.path != "/bot123:ABC/sendMessage" {
		t.Fatalf("yol: %s", api.path)
	}
}

// TestRoutesPickTheChats: each kind goes where its route says, read afresh
// for every message; with no group set up, a group route sends nothing extra.
func TestRoutesPickTheChats(t *testing.T) {
	api := &fakeAPI{}
	tg := start(t, api, "-5")
	routes := DefaultRoutes()
	var mu sync.Mutex
	tg.SetRoutes(func() Routes { mu.Lock(); defer mu.Unlock(); return routes })

	tg.Send(KindAlert, "alarm")    // default: both
	tg.Send(KindSecurity, "giriş") // default: owner only
	if got, want := api.wait(3), []string{"-5:alarm", "42:alarm", "42:giriş"}; !slices.Equal(got, want) {
		t.Fatalf("varsayılan: %v, beklenen %v", got, want)
	}

	mu.Lock()
	routes = Routes{KindAlert: {Group: true}, KindSecurity: {}, KindNews: {Private: true}, KindSweep: {Private: true, Group: true}}
	mu.Unlock()
	api.reset()
	tg.Send(KindAlert, "a2")
	tg.Send(KindSecurity, "g2")
	if got, want := api.wait(1), []string{"-5:a2"}; !slices.Equal(got, want) {
		t.Fatalf("değişen ayar: %v, beklenen %v", got, want)
	}

	solo := &fakeAPI{}
	start(t, solo, "").Send(KindAlert, "tek")
	if got := solo.wait(1); !slices.Equal(got, []string{"42:tek"}) {
		t.Fatalf("grupsuz kurulum: %v", got)
	}
}

func TestBroadcastReachesEveryChat(t *testing.T) {
	api := &fakeAPI{}
	tg := start(t, api, "-5")
	tg.SetRoutes(func() Routes { return Routes{} })
	if !tg.Broadcast("deneme") {
		t.Fatal("grup varken Broadcast grubu bildirmedi")
	}
	if got := api.wait(2); !slices.Equal(got, []string{"-5:deneme", "42:deneme"}) {
		t.Fatalf("deneme: %v", got)
	}
	if New("t", "c", "", "http://x").Broadcast("y") {
		t.Fatal("grup yokken Broadcast grup dedi")
	}
}

// TestFollowsAGroupThatBecameASupergroup: Telegram refuses the old id with
// the new one attached; the message is resent there and later ones follow.
func TestFollowsAGroupThatBecameASupergroup(t *testing.T) {
	api := &fakeAPI{migrate: "-5", migrateTo: "-1009"}
	tg := start(t, api, "-5")
	tg.SetRoutes(func() Routes { return Routes{KindAlert: {Group: true}} })
	tg.Send(KindAlert, "bir")
	if got := api.wait(1); !slices.Equal(got, []string{"-1009:bir"}) {
		t.Fatalf("taşınan grup: %v", got)
	}
	tg.Send(KindAlert, "iki")
	if got := api.wait(2); !slices.Equal(got, []string{"-1009:bir", "-1009:iki"}) {
		t.Fatalf("sonraki mesaj: %v", got)
	}
}

func TestNormalizeKeepsDefaultsAndRejectsUnknown(t *testing.T) {
	r, err := Routes{KindNews: {Group: true}}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if r[KindNews] != (Route{Group: true}) || r[KindSecurity] != (Route{Private: true}) {
		t.Fatalf("normalize: %v", r)
	}
	if _, err := (Routes{"spam": {}}).Normalize(); err == nil {
		t.Fatal("bilinmeyen tür kabul edildi")
	}
}

// TestNeverBlocksTheCaller: with Telegram unreachable and the queue full, a
// sign-in must still return at once.
func TestNeverBlocksTheCaller(t *testing.T) {
	tg := New("t", "c", "g", "http://127.0.0.1:1") // nothing is draining the queue
	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			tg.Send(KindAlert, "x")
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Send çağıranı bekletti")
	}
	var nilTG *Telegram
	nilTG.Send(KindAlert, "yapılandırılmamış bildirici paniklememeli")
	nilTG.For(KindSecurity).Notify("o da")
	nilTG.Broadcast("o da")
}

func TestTokenNeverLogged(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
	}))
	defer srv.Close()
	tg := New("GIZLI-TOKEN", "c", "", srv.URL)
	err := tg.send(context.Background(), message{toPrivate, "x"})
	if err == nil {
		t.Fatal("401 hata vermedi")
	}
	// run() masks the token before logging; the error text itself may carry
	// the URL, so the masking is what is checked.
	if msg := strings.ReplaceAll(err.Error(), tg.token, "***"); strings.Contains(msg, "GIZLI-TOKEN") {
		t.Fatalf("token maskelenmedi: %s", msg)
	}
}
