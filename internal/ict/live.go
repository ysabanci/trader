package ict

import (
	"runtime"
	"sort"
	"sync"
	"time"

	"trader/internal/market"
)

// LiveWindow is how many closed bars the chart reads at each close
// (server.ictBars): a formation is what that window showed.
const LiveWindow = 2000

// LiveWorkers is how many closes LiveSetups reads at once. A server with few
// cores keeps one for everything else.
var LiveWorkers = runtime.NumCPU()

// The live view and the whole-series view of formations are not the same
// thing. Read over a window of the last LiveWindow bars, a break's kind
// depends on the trend the window starts with and a target on the pools the
// window still holds; read over months of bars, the same break can be the
// other kind. A record measured on the whole series would then count
// formations the chart never showed, and miss ones it did. LiveSetups reads
// the series the way the chart did, close by close, so the record and the
// chart are of one thing.

// LiveContext is what a formation is placed by, read once for the whole
// series: the closed daily candles and the trend they gave, and the closed
// hourly candle ranges. A closed candle is the same whichever later close it
// is read from, so each close only uses the ones closed by then.
type LiveContext struct {
	Days  []HTF
	Trend func(int64) Dir
	CRT   []Range // closed 1h ranges, by End; model B only
}

// LiveSetups reads every close of a series from step from on as the chart
// would — the last LiveWindow bars closed by then — and returns the
// formations that appeared at each close, in order, qualified or all of
// them, with model B or without. Steps are independent and read in
// parallel; each sees only bars up to its own close. The outcomes are left
// to Follow.
func LiveSetups(cs []market.Candle, d time.Duration, from int, ctx LiveContext, qualified, withB bool) []Setup {
	ds := int64(d / time.Second)
	from = max(from, LiveWindow-1)
	if from >= len(cs) {
		return []Setup{}
	}
	found := make([][]Setup, len(cs))
	var wg sync.WaitGroup
	next := make(chan int, 1024)
	for range max(1, LiveWorkers) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for s := range next {
				found[s] = setupsAt(cs, s, ds, d, ctx, qualified, withB)
			}
		}()
	}
	for s := from; s < len(cs); s++ {
		next <- s
	}
	close(next)
	wg.Wait()
	out := []Setup{}
	for _, got := range found {
		out = append(out, got...)
	}
	return out
}

// SetupsNow are the formations that appear at the close of bar s: what a
// reading taken right then adds to what was already on the chart.
func SetupsNow(cs []market.Candle, s int, d time.Duration, ctx LiveContext, qualified, withB bool) []Setup {
	if s < 0 || s >= len(cs) {
		return []Setup{}
	}
	return setupsAt(cs, s, int64(d/time.Second), d, ctx, qualified, withB)
}

func setupsAt(cs []market.Candle, s int, ds int64, d time.Duration, ctx LiveContext, qualified, withB bool) []Setup {
	w := cs[max(0, s+1-LiveWindow) : s+1]
	now := cs[s].Time.Unix() + ds
	var got []Setup
	for _, x := range FindSetupsA(w, d, Find(w, d, Defaults), SetupDefaults) {
		if x.Known == now {
			got = append(got, x)
		}
	}
	if withB {
		known := ctx.CRT[:sort.Search(len(ctx.CRT), func(i int) bool { return ctx.CRT[i].End > now })]
		for len(known) > 0 && known[0].End < w[0].Time.Unix() {
			known = known[1:]
		}
		for _, x := range FindSetupsB(w, d, known, FindCISD(w), SetupDefaults) {
			if x.Known == now {
				got = append(got, x)
			}
		}
	}
	if qualified {
		return Qualify(got, ctx.Days, ctx.Trend)
	}
	Place(got, ctx.Trend)
	return got
}
