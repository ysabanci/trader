package store

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

// TestPushSubsFollowTheAccount: a browser's endpoint moves to whoever
// subscribes with it last; an account keeps its newest ten; a session that
// runs out keeps its browsers' subscriptions, and one ended on purpose —
// signing out, signing out elsewhere, a new password — drops them.
func TestPushSubsFollowTheAccount(t *testing.T) {
	s := open(t)
	now := time.Now()
	a, err := s.CreateUser("a@example.com", "x", now)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateUser("b@example.com", "x", now)
	if err != nil {
		t.Fatal(err)
	}
	session := func(hash string, userID int64) {
		t.Helper()
		if err := s.CreateSession(Session{Hash: hash, UserID: userID, Created: now, LastSeen: now, Expires: now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	session("sa", a.ID)
	session("sa2", a.ID)
	session("sb", b.ID)
	sub := func(n int) PushSub {
		return PushSub{Endpoint: fmt.Sprintf("https://fcm.googleapis.com/fcm/send/%d", n), P256dh: []byte{4, byte(n)}, Auth: []byte{byte(n)},
			Origin: "https://trader.example.com", Agent: "iPhone", Created: now.Add(time.Duration(n) * time.Second)}
	}
	subsOf := func(owner string) []PushSub {
		t.Helper()
		got, err := s.PushSubsOf(owner)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if err := s.AddPushSub(a.Owner(), "sa", sub(1)); err != nil {
		t.Fatal(err)
	}
	got := subsOf(a.Owner())
	if len(got) != 1 || got[0].Endpoint != sub(1).Endpoint || !bytes.Equal(got[0].P256dh, []byte{4, 1}) || got[0].Origin != "https://trader.example.com" {
		t.Fatalf("abonelik: %+v", got)
	}
	if here, _ := s.ClaimPushSub(a.Owner(), sub(1).Endpoint, "sa2"); !here {
		t.Fatal("ClaimPushSub: kendi aboneliği yok sayıldı")
	}
	if here, _ := s.ClaimPushSub(b.Owner(), sub(1).Endpoint, "sb"); here {
		t.Fatal("ClaimPushSub: başkasının aboneliği sayıldı")
	}
	// Claimed in sa2, it goes when sa2 is signed out of, not sa.
	if err := s.DeleteSession("sa"); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(a.Owner()); len(got) != 1 {
		t.Fatal("başka oturuma bağlanan abonelik eski oturumla gitti")
	}
	session("sa", a.ID)
	// Signing in again moves the account's own subscriptions to the new
	// session, and leaves another account's behind.
	if err := s.MovePushSubs("sa2", "sa", a.Owner()); err != nil {
		t.Fatal(err)
	}
	if err := s.MovePushSubs("sa", "sb", b.Owner()); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSession("sa2"); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(a.Owner()); len(got) != 1 {
		t.Fatal("yeni oturuma taşınan abonelik eski oturumla gitti")
	}
	session("sa2", a.ID)

	// The same browser, signed in as b, subscribes: it is b's now.
	if err := s.AddPushSub(b.Owner(), "sb", sub(1)); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(a.Owner()); len(got) != 0 {
		t.Fatalf("taşınan uç a'da kaldı: %+v", got)
	}
	if owners, _ := s.PushOwners(); len(owners) != 1 || owners[0] != b.Owner() {
		t.Fatalf("PushOwners: %v", owners)
	}

	// Eleven browsers for a: the oldest goes.
	for n := 2; n <= 12; n++ {
		if err := s.AddPushSub(a.Owner(), "sa", sub(n)); err != nil {
			t.Fatal(err)
		}
	}
	if got := subsOf(a.Owner()); len(got) != MaxPushSubs || got[0].Endpoint != sub(3).Endpoint {
		t.Fatalf("en eski düşmedi: %d abonelik, ilki %s", len(got), got[0].Endpoint)
	}

	// Sessions that run out keep their browsers.
	if _, err := s.PruneSessions(now.Add(2*time.Hour), time.Hour); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(a.Owner()); len(got) != MaxPushSubs {
		t.Fatalf("süresi dolan oturum %d aboneliği götürdü", MaxPushSubs-len(got))
	}
	session("sa", a.ID)
	session("sa2", a.ID)
	session("sb", b.ID)

	// "Sign out elsewhere" from sa2 drops sa's browsers and keeps sa2's.
	if err := s.AddPushSub(a.Owner(), "sa2", sub(20)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteOtherSessions(a.ID, "sa2"); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(a.Owner()); len(got) != 1 || got[0].Endpoint != sub(20).Endpoint {
		t.Fatalf("başka yerlerden çıkış: %+v", got)
	}
	// Signing out of sa2 drops its browser; b's stays.
	if err := s.DeleteSession("sa2"); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(a.Owner()); len(got) != 0 {
		t.Fatalf("çıkıştan sonra %d abonelik kaldı", len(got))
	}
	if got := subsOf(b.Owner()); len(got) != 1 {
		t.Fatalf("a'nın çıkışı b'yi etkiledi: %+v", got)
	}
	// A new password drops every browser of the account.
	if _, err := s.SetPassword(b.ID, "y", now); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(b.Owner()); len(got) != 0 {
		t.Fatalf("yeni şifreden sonra %d abonelik kaldı", len(got))
	}
	// So does signing out everywhere.
	s.AddPushSub(b.Owner(), "sb", sub(1))
	if _, err := s.DeleteUserSessions(b.ID); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(b.Owner()); len(got) != 0 {
		t.Fatal("her yerden çıkıştan sonra abonelik kaldı")
	}

	// An account removes only its own.
	s.AddPushSub(b.Owner(), "sb", sub(1))
	if err := s.DeletePushSub(a.Owner(), sub(1).Endpoint); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(b.Owner()); len(got) != 1 {
		t.Fatal("başka hesap b'nin aboneliğini sildi")
	}
	if err := s.DeletePushSub(b.Owner(), sub(1).Endpoint); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(b.Owner()); len(got) != 0 {
		t.Fatal("silinen abonelik kaldı")
	}
	s.AddPushSub(b.Owner(), "sb", sub(1))
	if err := s.ForgetPushEndpoint(sub(1).Endpoint); err != nil {
		t.Fatal(err)
	}
	if got := subsOf(b.Owner()); len(got) != 0 {
		t.Fatal("unutulan uç kaldı")
	}
}

// TestPushKeyIsMadeOnce: the key is made the first time and kept after.
func TestPushKeyIsMadeOnce(t *testing.T) {
	s := open(t)
	made := 0
	mk := func() ([]byte, error) { made++; return []byte(fmt.Sprintf("key-%d", made)), nil }
	k1, err := s.PushKey(mk)
	if err != nil {
		t.Fatal(err)
	}
	k2, err := s.PushKey(mk)
	if err != nil || string(k1) != "key-1" || string(k2) != "key-1" || made != 1 {
		t.Fatalf("anahtar: %q %q, %d kez üretildi, %v", k1, k2, made, err)
	}
}
