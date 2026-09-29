package store

import (
	"errors"
	"testing"
	"time"
)

var t0 = time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

func TestCreateAndFindUser(t *testing.T) {
	st := open(t)
	u, err := st.CreateUser("  Yigit@Example.COM ", "$argon2id$x", t0)
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "yigit@example.com" || u.Owner() != "user:1" {
		t.Fatalf("beklenmeyen kullanıcı: %+v owner=%s", u, u.Owner())
	}
	got, err := st.UserByEmail("YIGIT@example.com")
	if err != nil || got.ID != u.ID || got.PasswordHash != "$argon2id$x" {
		t.Fatalf("büyük/küçük harf duyarsız bulunamadı: %+v %v", got, err)
	}
	if _, err := st.CreateUser("yigit@EXAMPLE.com", "h", t0); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("aynı e-posta ikinci kez açıldı: %v", err)
	}
	if _, err := st.UserByEmail("yok@example.com"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("olmayan kullanıcı: %v", err)
	}
	if _, err := st.CreateUser("adres-degil", "h", t0); err == nil {
		t.Fatal("geçersiz e-posta kabul edildi")
	}
}

func session(hash string, uid int64, at time.Time) Session {
	return Session{Hash: hash, UserID: uid, Created: at, LastSeen: at, Expires: at.Add(7 * 24 * time.Hour), IP: "1.2.3.4", Agent: "test"}
}

func TestSessionLifetimes(t *testing.T) {
	st := open(t)
	u, _ := st.CreateUser("a@example.com", "h", t0)
	idle := 24 * time.Hour

	if err := st.CreateSession(session("s1", u.ID, t0)); err != nil {
		t.Fatal(err)
	}
	if got, _, err := st.SessionUser("s1", t0.Add(time.Hour), idle); err != nil || got.ID != u.ID {
		t.Fatalf("geçerli oturum çözülmedi: %v", err)
	}
	if _, _, err := st.SessionUser("yok", t0, idle); !errors.Is(err, ErrNoSession) {
		t.Fatalf("olmayan oturum: %v", err)
	}

	// Idle: untouched for a day ends it, and it stays ended.
	if _, _, err := st.SessionUser("s1", t0.Add(25*time.Hour), idle); !errors.Is(err, ErrNoSession) {
		t.Fatalf("hareketsiz oturum düşmedi: %v", err)
	}
	if _, _, err := st.SessionUser("s1", t0.Add(time.Hour), idle); !errors.Is(err, ErrNoSession) {
		t.Fatal("düşen oturum silinmemiş, geri geldi")
	}

	// Activity keeps it alive — but never past the absolute expiry.
	st.CreateSession(session("s2", u.ID, t0))
	for h := 20; h < 7*24; h += 20 {
		at := t0.Add(time.Duration(h) * time.Hour)
		if _, _, err := st.SessionUser("s2", at, idle); err != nil {
			t.Fatalf("%d. saatte aktif oturum düştü: %v", h, err)
		}
		st.TouchSession("s2", at)
	}
	if _, _, err := st.SessionUser("s2", t0.Add(7*24*time.Hour), idle); !errors.Is(err, ErrNoSession) {
		t.Fatalf("7 günlük üst sınır işlemedi: %v", err)
	}
}

func TestPasswordChangeEndsSessions(t *testing.T) {
	st := open(t)
	a, _ := st.CreateUser("a@example.com", "h1", t0)
	b, _ := st.CreateUser("b@example.com", "h1", t0)
	st.CreateSession(session("a1", a.ID, t0))
	st.CreateSession(session("a2", a.ID, t0))
	st.CreateSession(session("b1", b.ID, t0))

	ended, err := st.SetPassword(a.ID, "h2", t0.Add(time.Minute))
	if err != nil || ended != 2 {
		t.Fatalf("şifre değişimi %d oturum kapattı, 2 bekleniyordu: %v", ended, err)
	}
	if _, _, err := st.SessionUser("a1", t0, time.Hour); !errors.Is(err, ErrNoSession) {
		t.Fatal("şifre değişince oturum düşmedi")
	}
	if _, _, err := st.SessionUser("b1", t0, time.Hour); err != nil {
		t.Fatal("başka kullanıcının oturumu da düştü")
	}
	if u, _ := st.UserByEmail("a@example.com"); u.PasswordHash != "h2" {
		t.Fatal("şifre değişmedi")
	}
	if _, err := st.SetPassword(999, "x", t0); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("olmayan kullanıcı: %v", err)
	}
}

func TestDeleteUserSessionsAndPrune(t *testing.T) {
	st := open(t)
	u, _ := st.CreateUser("a@example.com", "h", t0)
	st.CreateSession(session("x1", u.ID, t0))
	st.CreateSession(session("x2", u.ID, t0))
	if n, _ := st.DeleteUserSessions(u.ID); n != 2 {
		t.Fatalf("%d oturum kapandı", n)
	}
	st.CreateSession(session("old", u.ID, t0))
	st.CreateSession(session("new", u.ID, t0.Add(48*time.Hour)))
	if n, _ := st.PruneSessions(t0.Add(50*time.Hour), 24*time.Hour); n != 1 {
		t.Fatalf("budama %d sildi, 1 bekleniyordu", n)
	}
	list, _ := st.SessionsFor(u.ID)
	if len(list) != 1 || list[0].Hash != "new" {
		t.Fatalf("kalan oturumlar yanlış: %+v", list)
	}
}

func TestAuthEventLog(t *testing.T) {
	st := open(t)
	for i, k := range []string{"login_fail", "login_fail", "login_ok"} {
		st.LogAuthEvent(AuthEvent{Time: t0.Add(time.Duration(i) * time.Second), Email: "A@example.com", Kind: k, IP: "1.2.3.4"})
	}
	ev, err := st.AuthEvents(10)
	if err != nil || len(ev) != 3 || ev[0].Kind != "login_ok" || ev[0].Email != "a@example.com" {
		t.Fatalf("günlük: %+v %v", ev, err)
	}
	if n, _ := st.PruneAuthEvents(t0.Add(time.Hour), 30*time.Minute); n != 3 {
		t.Fatalf("eski kayıtlar silinmedi: %d", n)
	}
}

// TestReassignOwnerMovesEverything checks the migration that hands the data
// kept under "local" to the first account: every personal table, nothing shared.
func TestReassignOwnerMovesEverything(t *testing.T) {
	st := open(t)
	const from = "local"
	st.AddWatch(from, "binance:BTCUSDT")
	st.AddWatch(from, "yahoo:EURUSD=X")
	st.SeedNewsSources(from, []NewsSource{{Name: "Kaynak", URL: "https://example.com/rss", Category: "makro", Tier: "ajans", Enabled: true}})
	st.AddTrade(from, Trade{Time: t0, Symbol: "binance:BTCUSDT", Side: "buy", Qty: 1, Price: 1})
	st.AddWatch("user:9", "binance:SOLUSDT") // someone else's row must not move

	moved, err := st.ReassignOwner(from, "user:1")
	if err != nil {
		t.Fatal(err)
	}
	if moved["watchlist"] != 2 || moved["trades"] != 1 || moved["news_sources"] != 1 || moved["news_seeded"] != 1 {
		t.Fatalf("taşınanlar eksik: %v", moved)
	}
	for _, tbl := range personalTables {
		var n int
		st.db.QueryRow("SELECT COUNT(*) FROM "+tbl+" WHERE owner=?", from).Scan(&n)
		if n != 0 {
			t.Fatalf("%s tablosunda %d satır eski sahipte kaldı", tbl, n)
		}
	}
	if w, _ := st.Watchlist("user:9"); len(w) != 1 {
		t.Fatal("başka kullanıcının satırı etkilendi")
	}
}

// TestReassignOwnerIsAllOrNothing: a clash midway must leave both sides as
// they were, not half-moved.
func TestReassignOwnerIsAllOrNothing(t *testing.T) {
	st := open(t)
	st.AddWatch("local", "binance:BTCUSDT")
	st.AddTrade("local", Trade{Time: t0, Symbol: "binance:BTCUSDT", Side: "buy", Qty: 1, Price: 1})
	st.AddWatch("user:1", "binance:BTCUSDT") // same primary key on the target

	if _, err := st.ReassignOwner("local", "user:1"); err == nil {
		t.Fatal("çakışma hata vermedi")
	}
	if w, _ := st.Watchlist("local"); len(w) != 1 {
		t.Fatal("çakışmada kaynak satır kayboldu")
	}
	if tr, _ := st.Trades("local"); len(tr) != 1 {
		t.Fatal("işlem yarım taşındı: geri alınmadı")
	}
}
