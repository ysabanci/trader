package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"trader/internal/health"
)

// TestHealthFollowsTheSends: a message tried again and one given up leave
// their error on the Sistem page, without the token; a later send marks it
// working again.
func TestHealthFollowsTheSends(t *testing.T) {
	api := &flaky{fail: []int{502, 403}}
	tg, _ := quick(t, api, nil)
	board := health.New()
	tg.SetHealth(board)
	tg.Send(KindAlert, "engelli")
	tg.Send(KindAlert, "sonraki")
	waitFor(t, "sonraki", func() bool { return len(api.received()) == 1 })
	waitFor(t, "durum", func() bool { s := board.Snapshot(); return len(s) == 1 && s[0].State == health.OK })
	c := board.Snapshot()[0]
	if c.Key != HealthKey || c.LastErr.IsZero() || !strings.Contains(c.Err, "403") || strings.Contains(c.Err, "123:ABC") {
		t.Fatalf("telegram satırı: %+v", c)
	}
}

// flaky answers with the statuses in fail, one per request, then accepts.
type flaky struct {
	mu   sync.Mutex
	fail []int
	body map[int]string
	got  []string
	hits int
}

func (f *flaky) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var m map[string]any
	json.NewDecoder(r.Body).Decode(&m)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hits++
	if len(f.fail) > 0 {
		code := f.fail[0]
		f.fail = f.fail[1:]
		w.WriteHeader(code)
		w.Write([]byte(f.body[code]))
		return
	}
	f.got = append(f.got, m["text"].(string))
}

func (f *flaky) received() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.got...)
}

// quick is a notifier whose retries come in milliseconds.
func quick(t *testing.T, h http.Handler, box Outbox) (*Telegram, context.CancelFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	tg := New("123:ABC", "42", "", srv.URL)
	if box != nil {
		tg.box = box
	}
	tg.delay = func(int) time.Duration { return 20 * time.Millisecond }
	tg.tick = 10 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go tg.Run(ctx)
	return tg, cancel
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("beklenmedi: %s", what)
}

// TestRetriesUntilTelegramTakesIt: a 5xx and a dropped connection are tried
// again; the message arrives once, in order with the next.
func TestRetriesUntilTelegramTakesIt(t *testing.T) {
	api := &flaky{fail: []int{502, 503}}
	tg, _ := quick(t, api, nil)
	tg.Send(KindAlert, "BTC 80K")
	tg.Send(KindAlert, "BTC 81K")
	waitFor(t, "iki mesaj", func() bool { return len(api.received()) == 2 })
	if got := api.received(); got[0] != "BTC 80K" || got[1] != "BTC 81K" {
		t.Fatalf("sıra/çift: %q", got)
	}
}

// TestRateLimitWaitsAsTold: a 429 holds every message for retry_after.
func TestRateLimitWaitsAsTold(t *testing.T) {
	api := &flaky{fail: []int{429}, body: map[int]string{429: `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 1","parameters":{"retry_after":1}}`}}
	tg, _ := quick(t, api, nil)
	start := time.Now()
	tg.Send(KindAlert, "x")
	waitFor(t, "mesaj", func() bool { return len(api.received()) == 1 })
	if waited := time.Since(start); waited < 900*time.Millisecond {
		t.Fatalf("429'da beklenmedi: %s", waited)
	}
}

// TestPermanentRefusalIsDropped: a 400/403 will not change; the message is
// given up and the next one still goes.
func TestPermanentRefusalIsDropped(t *testing.T) {
	api := &flaky{fail: []int{403}}
	box := &MemOutbox{}
	tg, _ := quick(t, api, box)
	tg.Send(KindAlert, "engelli")
	tg.Send(KindAlert, "sonraki")
	waitFor(t, "sonraki", func() bool { return len(api.received()) == 1 })
	if got := api.received(); got[0] != "sonraki" || box.Len() != 0 {
		t.Fatalf("kalıcı hata: %q, kuyrukta %d", got, box.Len())
	}
}

// TestLateAndStale: a message that waited is marked late; one that waited
// past MaxAge is not sent.
func TestLateAndStale(t *testing.T) {
	api := &flaky{}
	box := &MemOutbox{}
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	box.Put(toPrivate, "eski", now.Add(-13*time.Hour))
	box.Put(toPrivate, "gecikmiş", now.Add(-10*time.Minute))
	srv := httptest.NewServer(api)
	defer srv.Close()
	tg := New("t", "42", "", srv.URL)
	tg.box, tg.now = box, func() time.Time { return now }
	tg.deliver(context.Background())
	got := api.received()
	if len(got) != 1 || !strings.HasPrefix(got[0], "⏱ Gecikmeli · 14:50'de oluştu\n") || !strings.HasSuffix(got[0], "gecikmiş") || box.Len() != 0 {
		t.Fatalf("geç/eski: %q, kuyrukta %d", got, box.Len())
	}
}

// TestOutboxOutlivesTheRun: what could not be sent before a restart goes
// out after it, from the same outbox.
func TestOutboxOutlivesTheRun(t *testing.T) {
	box := &MemOutbox{}
	down := &flaky{fail: []int{502, 502, 502, 502, 502, 502, 502, 502, 502, 502, 502, 502, 502, 502, 502, 502, 502, 502, 502, 502}}
	tg, stop := quick(t, down, box)
	tg.Send(KindAlert, "yeniden başlatmaya kaldı")
	waitFor(t, "kuyruğa girmesi", func() bool { return box.Len() == 1 })
	stop()
	api := &flaky{}
	quick(t, api, box)
	waitFor(t, "yeni çalışmada gitmesi", func() bool { return len(api.received()) == 1 })
}

// TestOutboxIsBounded: a flood stops at OutboxLimit.
func TestOutboxIsBounded(t *testing.T) {
	box := &MemOutbox{}
	for i := 0; i < OutboxLimit; i++ {
		if err := box.Put(toPrivate, "x", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := box.Put(toPrivate, "taşan", time.Now()); err != ErrOutboxFull {
		t.Fatalf("sınır: %v", err)
	}
}

func TestBackoffGrowsToFiveMinutes(t *testing.T) {
	want := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second, 160 * time.Second, 5 * time.Minute, 5 * time.Minute}
	for i, w := range want {
		if got := backoff(i + 1); got != w {
			t.Fatalf("backoff(%d) = %s, %s bekleniyordu", i+1, got, w)
		}
	}
}
