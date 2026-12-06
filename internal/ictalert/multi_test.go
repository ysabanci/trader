package ictalert

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"trader/internal/market"
)

// TestMultiTellsEachAccountWhatItChose: one symbol several accounts watch is
// read once per close, and the change in the state of delivery the series
// ends with (an hourly bar closing at 05:00 New York, inside London) goes to
// the accounts whose kinds, frames and killzones it fits, and no other.
func TestMultiTellsEachAccountWhatItChose(t *testing.T) {
	t0 := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	all := series(t0)
	reads := map[string]int{}
	candles := func(_ context.Context, sym string, iv market.Interval, from, to time.Time) ([]market.Candle, error) {
		reads[sym+"|"+string(iv)]++
		var out []market.Candle
		for _, c := range all {
			if !c.Time.Before(from) && c.Time.Before(to) {
				out = append(out, c)
			}
		}
		return out, nil
	}
	const btc = "binance:BTCUSDT"
	h1 := []market.Interval{market.Hour1}
	subs := []Sub{
		{Owner: "a", Symbols: []string{btc}, Frames: h1, Kinds: []string{"cisd"}},               // yes
		{Owner: "b", Symbols: []string{btc}, Frames: h1, Kinds: []string{"mss"}},                // wrong kind
		{Owner: "c", Symbols: []string{btc}, Frames: []market.Interval{market.Hour4}},           // wrong frame
		{Owner: "d", Symbols: []string{btc}, Frames: h1, Zones: []string{"Londra"}},             // its killzone
		{Owner: "e", Symbols: []string{btc}, Frames: h1, Zones: []string{"NY AM"}},              // another killzone
		{Owner: "f", Symbols: []string{"binance:ETHUSDT"}, Frames: h1, Kinds: []string{"cisd"}}, // another symbol
	}
	told := map[string][]string{}
	m := NewMulti(candles, func() []Sub { return subs }, func(owner, text string) { told[owner] = append(told[owner], text) })
	last := len(all) - 1
	m.now = func() time.Time { return all[last-1].Time.Add(time.Hour + time.Second) } // before the last bar closes
	m.Check(context.Background())
	m.now = func() time.Time { return all[last].Time.Add(time.Hour + settle + time.Second) }
	m.Check(context.Background())

	var owners []string
	for o, msgs := range told {
		for _, s := range msgs {
			if strings.Contains(s, "BTC 1h CISD") {
				owners = append(owners, o)
				break
			}
		}
	}
	slices.Sort(owners)
	if !slices.Equal(owners, []string{"a", "d"}) {
		t.Fatalf("CISD giden hesaplar %v, [a d] bekleniyordu: %v", owners, told)
	}
	if len(told["f"]) != 1 || !strings.Contains(told["f"][0], "ETH") {
		t.Fatalf("ETH izleyen hesap yalnız ETH'yi almalıydı: %v", told["f"])
	}
	// Four accounts on BTC 1h, one reading; the second read is ETH's
	// watcher fetching BTC as its SMT pair.
	if reads[btc+"|1h"] != 2 {
		t.Fatalf("BTC 1h kapanışta iki kez (kendisi + ETH'nin eşi) okunmalıydı, %d", reads[btc+"|1h"])
	}

	// Nobody wants 4h any more: its watcher goes.
	subs = subs[:2]
	m.Check(context.Background())
	if _, ok := m.watchers[btc+"|4h"]; ok || len(m.watchers) != 1 {
		t.Fatalf("kimsenin istemediği izleyici kaldı: %v", m.watchers)
	}
}
