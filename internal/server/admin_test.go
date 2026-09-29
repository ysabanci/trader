package server

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"trader/internal/store"
)

func TestFirstAccountTakesOverLegacyData(t *testing.T) {
	e := newAuthEnv(t) // already has one account; start from an empty store instead
	st, _ := store.Open(filepath.Join(t.TempDir(), "fresh.db"))
	defer st.Close()
	e.srv.store = st
	e.srv.sessions.store = st

	st.AddWatch(LegacyOwner, "binance:BTCUSDT")
	st.AddTrade(LegacyOwner, store.Trade{Time: time.Now(), Symbol: "binance:BTCUSDT", Side: "buy", Qty: 1, Price: 1})

	resp, err := e.srv.admin(context.Background(), AdminRequest{Op: "add", Email: "ilk@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Message, "watchlist 1") || !strings.Contains(resp.Message, "trades 1") {
		t.Fatalf("taşıma raporu: %q", resp.Message)
	}
	if w, _ := st.Watchlist("user:1"); len(w) != 1 {
		t.Fatal("eski izleme listesi ilk hesaba geçmedi")
	}

	// A second account starts clean and takes nothing.
	st.AddWatch(LegacyOwner, "binance:ETHUSDT")
	resp, err = e.srv.admin(context.Background(), AdminRequest{Op: "add", Email: "ikinci@example.com", Password: testPassword})
	if err != nil || strings.Contains(resp.Message, "taşındı") {
		t.Fatalf("ikinci hesap eski veri aldı: %q %v", resp.Message, err)
	}
	if w, _ := st.Watchlist("user:2"); len(w) != 0 {
		t.Fatal("ikinci hesaba veri taşındı")
	}
}

func TestAdminEnforcesPolicyAndEndsSessions(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	if _, err := e.srv.admin(ctx, AdminRequest{Op: "add", Email: "x@example.com", Password: "kisa"}); err == nil {
		t.Fatal("kısa şifreyle hesap açıldı")
	}
	if _, err := e.srv.admin(ctx, AdminRequest{Op: "add", Email: testEmail, Password: testPassword}); err == nil {
		t.Fatal("aynı e-postayla ikinci hesap açıldı")
	}

	_, c := e.login(reqOpts{https: true})
	if _, err := e.srv.admin(ctx, AdminRequest{Op: "passwd", Email: testEmail, Password: "password1234"}); err == nil {
		t.Fatal("yaygın şifre kabul edildi")
	}
	resp, err := e.srv.admin(ctx, AdminRequest{Op: "passwd", Email: testEmail, Password: "yeni-uzun-cumle-sifre-9"})
	if err != nil || !strings.Contains(resp.Message, "1 oturum") {
		t.Fatalf("şifre değişimi: %q %v", resp.Message, err)
	}
	if w := e.do("GET", "/api/auth/me", reqOpts{cookie: c, https: true}); w.Code != 401 {
		t.Fatal("şifre değişince eski oturum açık kaldı")
	}
	if w, _ := e.login(reqOpts{https: true}); w.Code != 401 {
		t.Fatal("eski şifre hâlâ çalışıyor")
	}
	if w, _ := e.login(reqOpts{https: true, body: loginBody(testEmail, "yeni-uzun-cumle-sifre-9")}); w.Code != 200 {
		t.Fatal("yeni şifre çalışmıyor")
	}

	if resp, err := e.srv.admin(ctx, AdminRequest{Op: "list"}); err != nil || len(resp.Users) != 1 || resp.Users[0].Sessions != 1 {
		t.Fatalf("liste: %+v %v", resp, err)
	}
	if resp, err := e.srv.admin(ctx, AdminRequest{Op: "logout-all", Email: testEmail}); err != nil || !strings.HasPrefix(resp.Message, "1 ") {
		t.Fatalf("logout-all: %+v %v", resp, err)
	}
	if resp, err := e.srv.admin(ctx, AdminRequest{Op: "log"}); err != nil || len(resp.Events) < 4 {
		t.Fatalf("günlük: %d kayıt %v", len(resp.Events), err)
	}
	if _, err := e.srv.admin(ctx, AdminRequest{Op: "sil-her-seyi"}); err == nil {
		t.Fatal("bilinmeyen komut kabul edildi")
	}
}

func TestAdminRolesProfileAndReview(t *testing.T) {
	e := newAuthEnv(t)
	st, _ := store.Open(filepath.Join(t.TempDir(), "fresh.db"))
	defer st.Close()
	e.srv.store, e.srv.sessions.store = st, st
	m := &fakeMailer{}
	e.srv.SetMail(m, "https://trader.example")
	ctx := context.Background()

	if _, err := e.srv.admin(ctx, AdminRequest{Op: "add", Email: "ilk@example.com", Password: testPassword,
		Username: "yigits", FirstName: "Yiğit", LastName: "Sabancı"}); err != nil {
		t.Fatal(err)
	}
	e.srv.admin(ctx, AdminRequest{Op: "add", Email: "iki@example.com", Password: testPassword})
	first, _ := st.UserByEmail("ilk@example.com")
	second, _ := st.UserByEmail("iki@example.com")
	if !first.IsAdmin() || first.Username != "yigits" || first.FirstName != "Yiğit" || second.IsAdmin() {
		t.Fatalf("roller/profil: %+v / %+v", first, second)
	}
	if _, err := e.srv.admin(ctx, AdminRequest{Op: "profile", Email: "iki@example.com", Username: "yigits"}); err == nil {
		t.Fatal("başkasının kullanıcı adı alındı")
	}
	if _, err := e.srv.admin(ctx, AdminRequest{Op: "profile", Email: "iki@example.com", Username: "ikinci", Admin: true}); err != nil {
		t.Fatal(err)
	}
	if u, _ := st.UserByEmail("iki@example.com"); u.Username != "ikinci" || !u.IsAdmin() {
		t.Fatalf("profil güncellenmedi: %+v", u)
	}

	id1, _ := st.CreateRegistration(store.Registration{Username: "aday1", FirstName: "Ali", LastName: "Veli", Email: "a1@example.com", PasswordHash: "h"}, time.Now())
	id2, _ := st.CreateRegistration(store.Registration{Username: "aday2", FirstName: "Ayşe", LastName: "Nur", Email: "a2@example.com", PasswordHash: "h"}, time.Now())
	if resp, _ := e.srv.admin(ctx, AdminRequest{Op: "pending"}); len(resp.Requests) != 2 {
		t.Fatalf("bekleyenler: %+v", resp.Requests)
	}
	if _, err := e.srv.admin(ctx, AdminRequest{Op: "approve", ID: id1}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.srv.admin(ctx, AdminRequest{Op: "reject", ID: id2}); err != nil {
		t.Fatal(err)
	}
	if msgs := m.all(); len(msgs) != 1 || msgs[0].To != "a1@example.com" {
		t.Fatalf("yalnız onaylanana e-posta gitmeli: %+v", msgs)
	}
	if resp, _ := e.srv.admin(ctx, AdminRequest{Op: "pending"}); len(resp.Requests) != 0 {
		t.Fatal("karar verilen başvurular hâlâ bekliyor")
	}
}

// TestAdminSocket runs the real listener: it must be private to the owner and
// answer one request per connection.
func TestAdminSocket(t *testing.T) {
	e := newAuthEnv(t)
	dir, err := os.MkdirTemp("", "trsock") // short path: Unix socket paths are limited to ~104 bytes
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "admin.sock")
	os.WriteFile(path, nil, 0o600) // a regular file in the way must not be deleted
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.srv.ServeAdmin(ctx, path); err == nil || !strings.Contains(err.Error(), "soket değil") {
		t.Fatalf("soket olmayan dosya silindi ya da hata verilmedi: %v", err)
	}
	os.Remove(path)

	go e.srv.ServeAdmin(ctx, path)
	var fi os.FileInfo
	for i := 0; i < 100; i++ {
		if fi, err = os.Stat(path); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatal("soket oluşmadı")
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("soket izinleri %o, 600 olmalı", perm)
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	json.NewEncoder(conn).Encode(AdminRequest{Op: "list"})
	var resp AdminResponse
	if err := json.NewDecoder(conn).Decode(&resp); err != nil || !resp.OK || len(resp.Users) != 1 {
		t.Fatalf("soket yanıtı: %+v %v", resp, err)
	}

	cancel()
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("kapanışta soket silinmedi")
}
