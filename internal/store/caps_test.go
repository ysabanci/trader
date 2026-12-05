package store

import (
	"errors"
	"fmt"
	"testing"
)

// TestWatchlistIsCapped: a full list takes no new symbol, still answers for
// one it holds, and takes one again once a row is removed; other accounts
// are not counted.
func TestWatchlistIsCapped(t *testing.T) {
	s := open(t)
	for i := 0; i < MaxWatchPerOwner; i++ {
		if err := s.AddWatch("user:2", fmt.Sprintf("yahoo:S%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddWatch("user:2", "yahoo:FAZLA"); !errors.Is(err, ErrWatchlistFull) {
		t.Fatalf("dolu listeye eklendi: %v", err)
	}
	if err := s.AddWatch("user:2", "yahoo:S7"); err != nil {
		t.Fatalf("listedeki sembol yeniden eklenemedi: %v", err)
	}
	if err := s.AddWatch("user:3", "yahoo:FAZLA"); err != nil {
		t.Fatalf("başka hesap sayıldı: %v", err)
	}
	if err := s.RemoveWatch("user:2", "yahoo:S0"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddWatch("user:2", "yahoo:FAZLA"); err != nil {
		t.Fatalf("yer açılınca eklenemedi: %v", err)
	}
	items, _ := s.Watchlist("user:2")
	if len(items) != MaxWatchPerOwner || items[len(items)-1].Symbol != "yahoo:FAZLA" {
		t.Fatalf("%d satır, son %+v", len(items), items[len(items)-1])
	}
}

func TestNewsSourcesAreCapped(t *testing.T) {
	s := open(t)
	add := func(owner string, i int) error {
		return s.AddNewsSource(owner, NewsSource{Name: fmt.Sprintf("k%d", i), URL: fmt.Sprintf("https://example.com/%d.xml", i)})
	}
	for i := 0; i < MaxNewsSourcesPerOwner; i++ {
		if err := add("user:2", i); err != nil {
			t.Fatal(err)
		}
	}
	if err := add("user:2", 999); !errors.Is(err, ErrNewsSourcesFull) {
		t.Fatalf("dolu listeye kaynak eklendi: %v", err)
	}
	if err := add("user:3", 999); err != nil {
		t.Fatalf("başka hesap sayıldı: %v", err)
	}
	if err := add("user:3", 999); !errors.Is(err, ErrSourceNameTaken) {
		t.Fatalf("aynı isim: %v", err)
	}
}
