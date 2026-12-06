package store

import (
	"testing"
	"time"
)

// TestTelegramCodesAndLinks: a code is good once and only in its time, a new
// one replaces the account's last, and /stop from a chat unlinks every
// account that linked it.
func TestTelegramCodesAndLinks(t *testing.T) {
	s := open(t)
	now := time.Now()
	if err := s.NewTelegramCode("user:2", "eski", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.NewTelegramCode("user:2", "yeni", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.TakeTelegramCode("eski", now); ok {
		t.Fatal("yerine yenisi alınmış kod geçti")
	}
	if o, ok, err := s.TakeTelegramCode("yeni", now); !ok || o != "user:2" || err != nil {
		t.Fatalf("kod: %q %v %v", o, ok, err)
	}
	if _, ok, _ := s.TakeTelegramCode("yeni", now); ok {
		t.Fatal("kod iki kez kullanıldı")
	}
	s.NewTelegramCode("user:3", "gec", now.Add(time.Minute))
	if _, ok, _ := s.TakeTelegramCode("gec", now.Add(2*time.Minute)); ok {
		t.Fatal("süresi geçmiş kod geçti")
	}

	s.LinkTelegram("user:2", "77", "@a", now)
	s.LinkTelegram("user:3", "77", "@a", now)
	s.LinkTelegram("user:4", "99", "@b", now)
	s.LinkTelegram("user:4", "98", "@b", now) // relinked: the new chat replaces the old
	if l, ok, _ := s.TelegramLinkOf("user:4"); !ok || l.Chat != "98" {
		t.Fatalf("yeniden bağlama: %+v %v", l, ok)
	}
	owners, err := s.UnlinkTelegramChat("77")
	if err != nil || len(owners) != 2 {
		t.Fatalf("/stop: %v %v", owners, err)
	}
	if got, _ := s.TelegramLinkedOwners(); len(got) != 1 || got[0] != "user:4" {
		t.Fatalf("kalan: %v", got)
	}
}
