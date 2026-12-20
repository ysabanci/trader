package server

import (
	"context"
	"errors"
	"strings"
	"testing"

	"trader/internal/auth"
	"trader/internal/store"
)

const goneEmail, gonePassword = "giden@example.com", "giden-kisi-uzun-sifre-77"

// withSecond adds an ordinary account beside the environment's and signs in.
func withSecond(t *testing.T, e *authEnv) (store.User, reqOpts) {
	t.Helper()
	hash, err := auth.HashPassword(context.Background(), gonePassword)
	if err != nil {
		t.Fatal(err)
	}
	u, err := e.st.CreateUser(goneEmail, hash, e.clock)
	if err != nil {
		t.Fatal(err)
	}
	w, c := e.login(reqOpts{body: loginBody(goneEmail, gonePassword), https: true})
	if w.Code != 200 || c == nil {
		t.Fatalf("giriş: %d %s", w.Code, w.Body)
	}
	return u, reqOpts{cookie: c, https: true}
}

func TestDeleteAccount(t *testing.T) {
	e := newAuthEnv(t)
	u, o := withSecond(t, e)
	e.st.AddWatch(u.Owner(), "binance:SOLUSDT")

	if w := e.do("POST", "/api/auth/delete-account", reqOpts{body: `{"current":"x"}`, https: true}); w.Code != 401 {
		t.Fatalf("oturumsuz: %d", w.Code)
	}
	o.body = `{"current":"yanlis-sifre-uzun-12"}`
	if w := e.do("POST", "/api/auth/delete-account", o); w.Code != 400 || !strings.Contains(w.Body.String(), `"field":"current"`) {
		t.Fatalf("yanlış şifre: %d %s", w.Code, w.Body)
	}
	if _, err := e.st.UserByID(u.ID); err != nil {
		t.Fatalf("yanlış şifre hesabı sildi: %v", err)
	}

	o.body = `{"current":"` + gonePassword + `"}`
	w := e.do("POST", "/api/auth/delete-account", o)
	if w.Code != 204 {
		t.Fatalf("silme: %d %s", w.Code, w.Body)
	}
	if c := w.Header().Get("Set-Cookie"); !strings.Contains(c, "Max-Age=0") {
		t.Fatalf("çerez silinmedi: %q", c)
	}
	if _, err := e.st.UserByID(u.ID); !errors.Is(err, store.ErrUserNotFound) {
		t.Fatalf("hesap duruyor: %v", err)
	}
	o.body = ""
	if w := e.do("GET", "/api/auth/me", o); w.Code != 401 {
		t.Fatalf("silinen hesabın oturumu açık: %d", w.Code)
	}
	if w, _ := e.login(reqOpts{body: loginBody(goneEmail, gonePassword), https: true}); w.Code != 401 {
		t.Fatalf("silinen hesapla giriş: %d", w.Code)
	}
	all := e.note.all()
	told := all[len(all)-1]
	if !strings.Contains(told, "silindi (#2)") || strings.Contains(told, goneEmail) {
		t.Fatalf("yöneticiye giden: %q", told)
	}
}

// TestDeleteAccountIsThrottled: guesses count against the sign-in throttle,
// and past it the right password is not even tried.
func TestDeleteAccountIsThrottled(t *testing.T) {
	e := newAuthEnv(t)
	u, o := withSecond(t, e)
	o.body = `{"current":"yanlis-sifre-uzun-12"}`
	code := 0
	for i := 0; i < 20 && code != 429; i++ {
		code = e.do("POST", "/api/auth/delete-account", o).Code
	}
	o.body = `{"current":"` + gonePassword + `"}`
	if w := e.do("POST", "/api/auth/delete-account", o); code != 429 || w.Code != 429 {
		t.Fatalf("sınır yok: %d, %d", code, w.Code)
	}
	if _, err := e.st.UserByID(u.ID); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteLastAdminIsRefused(t *testing.T) {
	e := newAuthEnv(t)
	u, _ := e.st.UserByEmail(testEmail)
	if err := e.st.SetRole(u.ID, store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	_, c := e.login(reqOpts{https: true})
	w := e.do("POST", "/api/auth/delete-account", reqOpts{body: `{"current":"` + testPassword + `"}`, cookie: c, https: true})
	if w.Code != 409 || !strings.Contains(w.Body.String(), "tek yönetici") {
		t.Fatalf("tek yönetici: %d %s", w.Code, w.Body)
	}
}

// TestAdminDeletes: the operator's command, for a request that came by mail.
func TestAdminDeletes(t *testing.T) {
	e := newAuthEnv(t)
	u, _ := withSecond(t, e)
	if _, err := e.srv.admin(context.Background(), AdminRequest{Op: "delete", Email: "yok@example.com"}); !errors.Is(err, store.ErrUserNotFound) {
		t.Fatalf("olmayan hesap: %v", err)
	}
	if _, err := e.srv.admin(context.Background(), AdminRequest{Op: "delete", Email: "Giden@Example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.UserByID(u.ID); !errors.Is(err, store.ErrUserNotFound) {
		t.Fatalf("hesap duruyor: %v", err)
	}
}
