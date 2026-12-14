package live

import (
	"testing"
	"time"
)

// got drains what ch holds now. Publish has finished sending when it
// returns, so nothing more is on its way.
func got(ch <-chan Event) []Event {
	var out []Event
	for {
		select {
		case ev := <-ch:
			out = append(out, ev)
		default:
			return out
		}
	}
}

func symbols(evs []Event) []string {
	var out []string
	for _, ev := range evs {
		switch d := ev.Data.(type) {
		case Quote:
			out = append(out, "q:"+d.Symbol)
		case Bar:
			out = append(out, "b:"+d.Symbol)
		default:
			out = append(out, ev.Type)
		}
	}
	return out
}

func set(syms ...string) map[string]bool {
	m := map[string]bool{}
	for _, s := range syms {
		m[s] = true
	}
	return m
}

func expect(t *testing.T, who string, ch <-chan Event, want ...string) {
	t.Helper()
	have := symbols(got(ch))
	if len(have) != len(want) {
		t.Fatalf("%s: %v aldı, %v beklenirdi", who, have, want)
	}
	for i := range want {
		if have[i] != want[i] {
			t.Fatalf("%s: %v aldı, %v beklenirdi", who, have, want)
		}
	}
}

// TestHubSendsEachEventWhereItIsWanted: a narrowed page gets the quotes and
// bars of its own symbols and the events addressed to its own account; a
// page not narrowed yet gets every price; the engines get everything, a
// symbol no page watches included; an event for everyone reaches everyone.
func TestHubSendsEachEventWhereItIsWanted(t *testing.T) {
	h := NewHub()
	defer h.Close()
	engine, stopEngine := h.Subscribe()
	defer stopEngine()
	a := h.SubscribeFor("a")
	defer a.Close()
	a.Narrow(set("X"), set("X"))
	b := h.SubscribeFor("b")
	defer b.Close()
	b.Narrow(set("Y"), set())
	c := h.SubscribeFor("c") // not narrowed yet
	defer c.Close()

	h.PublishQuote(Quote{Symbol: "X"})
	expect(t, "a", a.C, "q:X")
	expect(t, "b", b.C)
	expect(t, "c", c.C, "q:X")
	expect(t, "motor", engine, "q:X")

	h.PublishQuote(Quote{Symbol: "Z"}) // nobody's page shows it
	expect(t, "a", a.C)
	expect(t, "b", b.C)
	expect(t, "c", c.C, "q:Z")
	expect(t, "motor", engine, "q:Z")

	h.PublishBar(Bar{Symbol: "Y"}) // b prices Y but has no chart of it
	expect(t, "a", a.C)
	expect(t, "b", b.C)
	expect(t, "c", c.C, "b:Y")
	expect(t, "motor", engine, "b:Y")

	h.Publish(Event{Type: "alert", Owner: "a", Data: map[string]any{}})
	expect(t, "a", a.C, "alert")
	expect(t, "b", b.C)
	expect(t, "c", c.C)
	expect(t, "motor", engine, "alert")

	h.PublishStatus(Status{Source: "binance"})
	for name, ch := range map[string]<-chan Event{"a": a.C, "b": b.C, "c": c.C, "motor": engine} {
		expect(t, name, ch, "status")
	}

	a.Narrow(set("Y"), set())
	h.PublishQuote(Quote{Symbol: "X"})
	h.PublishQuote(Quote{Symbol: "Y"})
	expect(t, "a", a.C, "q:Y")
	expect(t, "b", b.C, "q:Y")
	got(c.C)
	got(engine)

	a.Widen()
	h.PublishQuote(Quote{Symbol: "Z"})
	expect(t, "a", a.C, "q:Z")
}

// TestHubForgetsClosedSubscriptions: a closed subscription leaves nothing in
// any index, closing twice is harmless, and so is closing after the hub.
func TestHubForgetsClosedSubscriptions(t *testing.T) {
	h := NewHub()
	_, stopEngine := h.Subscribe()
	a := h.SubscribeFor("a")
	a.Narrow(set("X", "Y"), set("X"))
	b := h.SubscribeFor("b")
	a.Close()
	a.Close()
	stopEngine()
	b.Close()
	h.mu.RLock()
	left := len(h.subs) + len(h.wide) + len(h.anyone) + len(h.quoteBy) + len(h.barBy) + len(h.ownerBy)
	h.mu.RUnlock()
	if left != 0 {
		t.Fatalf("abonelikler kapandı ama indekste %d kayıt kaldı", left)
	}

	c := h.SubscribeFor("c")
	h.Close()
	if _, open := <-c.C; open {
		t.Fatal("hub kapandı ama abonelik açık")
	}
	c.Close()
	c.Narrow(set("X"), nil)
	if d := h.SubscribeFor("d"); d == nil {
		t.Fatal("kapanmış hub abonelik vermedi")
	} else if _, open := <-d.C; open {
		t.Fatal("kapanmış hubdan açık abonelik geldi")
	}
}

// TestHubDropsForASlowSubscriber: a page that stops reading loses quotes
// rather than holding up the feed.
func TestHubDropsForASlowSubscriber(t *testing.T) {
	h := NewHub()
	defer h.Close()
	a := h.SubscribeFor("a")
	defer a.Close()
	a.Narrow(set("X"), nil)
	done := make(chan struct{})
	go func() {
		for range 1000 {
			h.PublishQuote(Quote{Symbol: "X"})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("okumayan bir abone yayını durdurdu")
	}
	if n := len(got(a.C)); n != 256 {
		t.Fatalf("tampon %d olay tuttu, 256 beklenirdi", n)
	}
}
