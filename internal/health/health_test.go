package health

import (
	"errors"
	"testing"
	"time"
)

func TestBoardKeepsOrderAndLastSuccess(t *testing.T) {
	b := New()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return now }
	b.Define("backup", "Sunucu", "Yerel yedek", 36*time.Hour)
	b.Define("telegram", "Bildirim", "Telegram", 0)

	got := b.Snapshot()
	if len(got) != 2 || got[0].Key != "backup" || got[1].Key != "telegram" || got[0].State != Unknown {
		t.Fatalf("defined, nothing reported: %+v", got)
	}

	b.OK("backup", "trader.db 77 MB")
	now = now.Add(time.Hour)
	b.Fail("backup", errors.New("disk dolu"))
	c := b.Snapshot()[0]
	if c.State != Fail || c.Err != "disk dolu" || c.Detail != "trader.db 77 MB" ||
		!c.LastOK.Equal(now.Add(-time.Hour)) || !c.LastErr.Equal(now) {
		t.Fatalf("a failure keeps the last success: %+v", c)
	}

	b.OK("backup", "trader.db 78 MB")
	if c := b.Snapshot()[0]; c.State != OK || c.Err != "disk dolu" {
		t.Fatalf("a success after a failure: %+v (the last error stays for the page)", c)
	}
}

func TestBoardShowsAStaleSuccessAsAFailure(t *testing.T) {
	b := New()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return now }
	b.Define("backup", "Sunucu", "Yerel yedek", 36*time.Hour)
	b.OK("backup", "")

	now = now.Add(35 * time.Hour)
	if c := b.Snapshot()[0]; c.State != OK {
		t.Fatalf("35 h old: %+v", c)
	}
	now = now.Add(2 * time.Hour)
	if c := b.Snapshot()[0]; c.State != Fail || c.Err != "son başarı 37 sa önce" {
		t.Fatalf("37 h old: %+v", c)
	}
}

func TestBoardTakesUndefinedKeysAndNil(t *testing.T) {
	b := New()
	b.Warn("news:CoinDesk", "http 429")
	if c := b.Snapshot()[0]; c.Name != "news:CoinDesk" || c.State != Warn || c.Err != "http 429" {
		t.Fatalf("reported before any Define: %+v", c)
	}
	b.Define("news:CoinDesk", "Haberler", "CoinDesk", time.Hour)
	if c := b.Snapshot()[0]; c.Name != "CoinDesk" || c.State != Warn {
		t.Fatalf("defined after: %+v", c)
	}

	var none *Board
	none.Define("x", "g", "x", 0)
	none.OK("x", "")
	none.Fail("x", nil)
	if none.Snapshot() != nil {
		t.Fatal("a nil board reports nothing")
	}
}

func TestBoardPrune(t *testing.T) {
	b := New()
	b.Define("backup", "Sunucu", "Yerel yedek", 0)
	b.OK("news:A", "")
	b.OK("news:B", "")
	b.OK("news:C", "")
	b.Prune("news:", func(k string) bool { return k == "news:B" })
	var keys []string
	for _, c := range b.Snapshot() {
		keys = append(keys, c.Key)
	}
	if len(keys) != 2 || keys[0] != "backup" || keys[1] != "news:B" {
		t.Fatalf("after pruning: %v", keys)
	}
	b.OK("news:A", "")
	if s := b.Snapshot(); len(s) != 3 || s[2].Key != "news:A" {
		t.Fatalf("a pruned key reported again: %+v", s)
	}
}

func TestAgo(t *testing.T) {
	for d, want := range map[time.Duration]string{
		45 * time.Second: "45 sn", 12 * time.Minute: "12 dk", 3 * time.Hour: "3 sa",
		47 * time.Hour: "47 sa", 50 * time.Hour: "2 gün",
	} {
		if got := Ago(d); got != want {
			t.Errorf("Ago(%v) = %q, want %q", d, got, want)
		}
	}
}
