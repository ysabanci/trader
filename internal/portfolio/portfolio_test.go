package portfolio

import (
	"math"
	"testing"
	"time"

	"trader/internal/store"
)

var day0 = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

func trade(n int, symbol, side string, qty, price, fee float64) store.Trade {
	return store.Trade{
		Time: day0.AddDate(0, 0, n), Symbol: symbol, Side: side,
		Qty: qty, Price: price, Fee: fee,
	}
}

func approx(t *testing.T, got, want, tol float64, msg string) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %v, want %v (±%v)", msg, got, want, tol)
	}
}

func only(t *testing.T, s Summary) Position {
	t.Helper()
	if len(s.Positions) != 1 {
		t.Fatalf("want 1 open position, got %d", len(s.Positions))
	}
	return s.Positions[0]
}

func TestSingleBuy(t *testing.T) {
	s := Build([]store.Trade{trade(0, "binance:BTCUSDT", "buy", 2, 100, 4)},
		map[string]Quote{"binance:BTCUSDT": {Price: 150}})
	p := only(t, s)
	approx(t, p.Qty, 2, 1e-9, "qty")
	approx(t, p.AvgCost, 102, 1e-9, "avg cost includes the commission")
	approx(t, p.CostBasis, 204, 1e-9, "cost basis")
	approx(t, p.MarketValue, 300, 1e-9, "market value")
	approx(t, p.UnrealizedPnL, 96, 1e-9, "unrealized P&L")
}

func TestFIFORealizedPnL(t *testing.T) {
	// Lots at an effective 101 and 201; selling one unit at an effective 299
	// must consume the older lot.
	s := Build([]store.Trade{
		trade(0, "X", "buy", 1, 100, 1),
		trade(1, "X", "buy", 1, 200, 1),
		trade(2, "X", "sell", 1, 300, 1),
	}, map[string]Quote{"X": {Price: 250}})

	p := only(t, s)
	approx(t, p.RealizedPnL, 198, 1e-9, "realized P&L on the first lot")
	approx(t, p.Qty, 1, 1e-9, "one lot remains")
	approx(t, p.AvgCost, 201, 1e-9, "remaining lot keeps its own cost")
	approx(t, p.Fees, 3, 1e-9, "fees")
	approx(t, s.RealizedPnL, 198, 1e-9, "book realized P&L")
}

func TestFullExitMovesToClosed(t *testing.T) {
	s := Build([]store.Trade{
		trade(0, "X", "buy", 3, 100, 0),
		trade(1, "X", "sell", 3, 120, 0),
	}, map[string]Quote{"X": {Price: 130}})

	if len(s.Positions) != 0 {
		t.Fatalf("want no open positions, got %d", len(s.Positions))
	}
	if len(s.Closed) != 1 {
		t.Fatalf("want 1 closed position, got %d", len(s.Closed))
	}
	approx(t, s.Closed[0].RealizedPnL, 60, 1e-9, "realized P&L")
	approx(t, s.UnrealizedPnL, 0, 1e-9, "no unrealized P&L left")
	approx(t, s.TotalPnL, 60, 1e-9, "total P&L")
}

func TestPartialExitKeepsRemainder(t *testing.T) {
	s := Build([]store.Trade{
		trade(0, "X", "buy", 10, 50, 0),
		trade(1, "X", "sell", 4, 60, 0),
	}, map[string]Quote{"X": {Price: 70}})

	p := only(t, s)
	approx(t, p.RealizedPnL, 40, 1e-9, "realized on 4 units")
	approx(t, p.Qty, 6, 1e-9, "6 units remain")
	approx(t, p.UnrealizedPnL, 120, 1e-9, "unrealized on the remainder")
}

func TestShortPosition(t *testing.T) {
	// Sell first, then cover lower: the position is short and profits.
	s := Build([]store.Trade{
		trade(0, "X", "sell", 2, 100, 0),
		trade(1, "X", "buy", 1, 80, 0),
	}, map[string]Quote{"X": {Price: 90}})

	p := only(t, s)
	approx(t, p.Qty, -1, 1e-9, "one unit still short")
	approx(t, p.RealizedPnL, 20, 1e-9, "realized on the covered unit")
	approx(t, p.MarketValue, -90, 1e-9, "short market value is negative")
	approx(t, p.UnrealizedPnL, 10, 1e-9, "unrealized on the open short")
}

func TestMissingPriceWarnsAndFallsBackToCost(t *testing.T) {
	s := Build([]store.Trade{trade(0, "X", "buy", 1, 100, 0)}, map[string]Quote{})
	p := only(t, s)
	approx(t, p.LastPrice, 100, 1e-9, "falls back to average cost")
	approx(t, p.UnrealizedPnL, 0, 1e-9, "no phantom P&L")
	if len(s.Warnings) != 1 {
		t.Fatalf("want 1 warning, got %v", s.Warnings)
	}
}

func TestWeightsSumTo100(t *testing.T) {
	s := Build([]store.Trade{
		trade(0, "A", "buy", 1, 100, 0),
		trade(0, "B", "buy", 1, 300, 0),
	}, map[string]Quote{"A": {Price: 100}, "B": {Price: 300}})

	var sum float64
	for _, p := range s.Positions {
		sum += p.WeightPct
	}
	approx(t, sum, 100, 1e-9, "weights")
	if s.Positions[0].Symbol != "B" {
		t.Fatalf("positions must be ranked by value, got %q first", s.Positions[0].Symbol)
	}
}

func TestNetInvested(t *testing.T) {
	s := Build([]store.Trade{
		trade(0, "X", "buy", 1, 100, 2),  // 102 out
		trade(1, "X", "sell", 1, 150, 3), // 147 in
	}, map[string]Quote{"X": {Price: 150}})
	approx(t, s.NetInvested, -45, 1e-9, "net cash: 102 paid in, 147 taken out")
}

func TestOutOfOrderTradesAreSorted(t *testing.T) {
	// The sell is passed first but happens later; FIFO must still see the buy.
	s := Build([]store.Trade{
		trade(5, "X", "sell", 1, 120, 0),
		trade(1, "X", "buy", 1, 100, 0),
	}, map[string]Quote{"X": {Price: 130}})
	if len(s.Closed) != 1 {
		t.Fatalf("want the position closed, got %d open", len(s.Positions))
	}
	approx(t, s.RealizedPnL, 20, 1e-9, "realized P&L")
}

func TestEmptyLedger(t *testing.T) {
	s := Build(nil, nil)
	if len(s.Positions) != 0 || len(s.Closed) != 0 {
		t.Fatal("want an empty book")
	}
	approx(t, s.TotalPnL, 0, 1e-9, "total P&L")
}

// With every position closed the open cost basis is zero; dividing by it
// reported 0% while the book was sitting on a real profit.
func TestFullyClosedBookStillReportsReturn(t *testing.T) {
	s := Build([]store.Trade{
		trade(0, "X", "buy", 1, 100, 0),
		trade(1, "X", "sell", 1, 150, 0),
	}, map[string]Quote{"X": {Price: 150}})

	approx(t, s.TotalPnL, 50, 1e-9, "total P&L")
	approx(t, s.Deployed, 100, 1e-9, "capital deployed")
	approx(t, s.TotalPnLPct, 50, 1e-9, "return on the capital that was deployed")
}

func TestReturnCountsCapitalFromBothOpenAndClosedPositions(t *testing.T) {
	s := Build([]store.Trade{
		trade(0, "CLOSED", "buy", 1, 100, 0),
		trade(1, "CLOSED", "sell", 1, 110, 0), // +10 on 100 deployed
		trade(2, "OPEN", "buy", 1, 100, 0),
	}, map[string]Quote{"OPEN": {Price: 130}}) // +30 on 100 deployed

	approx(t, s.Deployed, 200, 1e-9, "deployed across both symbols")
	approx(t, s.TotalPnL, 40, 1e-9, "total P&L")
	approx(t, s.TotalPnLPct, 20, 1e-9, "40 on 200 deployed")
}

func TestDeployedCountsEachEntryOnce(t *testing.T) {
	// Scaling out and back in redeploys capital; scaling out alone does not.
	s := Build([]store.Trade{
		trade(0, "X", "buy", 2, 100, 0),
		trade(1, "X", "sell", 1, 120, 0),
	}, map[string]Quote{"X": {Price: 120}})
	approx(t, s.Deployed, 200, 1e-9, "only the entry deploys capital")
}
