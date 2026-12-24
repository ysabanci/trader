package live

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"trader/internal/market"
)

// partly answers for the symbols it knows and counts who asked for what.
type partly struct {
	mu    sync.Mutex
	known map[string]bool
	asked map[string]int
}

func (p *partly) Quote(_ context.Context, ref string) (market.Quote, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked[ref]++
	if !p.known[ref] {
		return market.Quote{}, errors.New("http 404")
	}
	return market.Quote{Price: 1, Open: 1, PrevClose: 1, Time: time.Unix(1, 0)}, nil
}
func (p *partly) LastPrice(context.Context, string) (float64, time.Time, error) {
	return 0, time.Time{}, errors.New("http 404")
}
func (p *partly) Candles(context.Context, string, market.Interval, time.Time, time.Time) ([]market.Candle, error) {
	return nil, errors.New("http 404")
}

// TestFailingSymbolRests: a symbol that never answers is asked less and less
// often, the others every round, and it is back at once when it answers.
func TestFailingSymbolRests(t *testing.T) {
	src := &partly{known: map[string]bool{"yahoo:A": true}, asked: map[string]int{}}
	p := NewPoller(NewHub(), src)
	clock := time.Unix(1_700_000_000, 0)
	p.now = func() time.Time { return clock }
	p.SetSymbols([]string{"yahoo:A", "yahoo:YOK"})
	const rounds = 240 // an hour, a round every 15 s
	for range rounds {
		p.round(context.Background())
		clock = clock.Add(15 * time.Second)
	}
	if src.asked["yahoo:A"] != rounds {
		t.Fatalf("cevap veren sembol %d turda %d kez soruldu", rounds, src.asked["yahoo:A"])
	}
	if n := src.asked["yahoo:YOK"]; n < 5 || n > 20 {
		t.Fatalf("cevapsız sembol bir saatte %d kez soruldu", n)
	}
	src.known["yahoo:YOK"] = true
	clock = clock.Add(maxRest)
	p.round(context.Background())
	if len(p.resting) != 0 {
		t.Fatalf("cevap veren sembol hâlâ bekletiliyor: %v", p.resting)
	}
}

// TestProviderAwayRestsNobody: when nothing answers it is the provider that is
// gone; every symbol is still asked, so all are back with it.
func TestProviderAwayRestsNobody(t *testing.T) {
	src := &partly{known: map[string]bool{}, asked: map[string]int{}}
	p := NewPoller(NewHub(), src)
	p.SetSymbols([]string{"yahoo:A", "yahoo:B"})
	for range 12 {
		p.round(context.Background())
	}
	if src.asked["yahoo:A"] != 12 || src.asked["yahoo:B"] != 12 {
		t.Fatalf("kaynak yokken semboller bekletildi: %v", src.asked)
	}
}

// TestManySymbolsAreAllAsked: with many symbols they are asked a few at a time,
// each once a round.
func TestManySymbolsAreAllAsked(t *testing.T) {
	src := &partly{known: map[string]bool{}, asked: map[string]int{}}
	var all []string
	for i := range 90 {
		ref := fmt.Sprintf("yahoo:S%d", i)
		all = append(all, ref)
		src.known[ref] = true
	}
	p := NewPoller(NewHub(), src)
	p.SetSymbols(all)
	p.round(context.Background())
	for _, ref := range all {
		if src.asked[ref] != 1 {
			t.Fatalf("%s bir turda %d kez soruldu", ref, src.asked[ref])
		}
	}
	if got := p.awake(all); !slices.Equal(got, all) {
		t.Fatal("sağlam sembol bekletildi")
	}
}
