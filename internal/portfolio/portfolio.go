// Package portfolio turns a trade ledger into positions and profit-and-loss.
package portfolio

import (
	"math"
	"sort"
	"strings"
	"time"

	"trader/internal/store"
)

// Position is the current holding in one symbol.
type Position struct {
	Symbol        string    `json:"symbol"`
	Qty           float64   `json:"qty"` // negative when short
	AvgCost       float64   `json:"avgCost"`
	CostBasis     float64   `json:"costBasis"`
	LastPrice     float64   `json:"lastPrice"`
	PriceTime     time.Time `json:"priceTime"`
	MarketValue   float64   `json:"marketValue"`
	UnrealizedPnL float64   `json:"unrealizedPnl"`
	UnrealizedPct float64   `json:"unrealizedPct"`
	RealizedPnL   float64   `json:"realizedPnl"`
	Fees          float64   `json:"fees"`
	WeightPct     float64   `json:"weightPct"`
	Trades        int       `json:"trades"`
	Deployed      float64   `json:"deployed"` // capital ever put into this symbol
}

// Summary is the whole book.
type Summary struct {
	Positions     []Position `json:"positions"`
	Closed        []Position `json:"closed"` // fully exited symbols, kept for realized P&L
	MarketValue   float64    `json:"marketValue"`
	CostBasis     float64    `json:"costBasis"`
	UnrealizedPnL float64    `json:"unrealizedPnl"`
	RealizedPnL   float64    `json:"realizedPnl"`
	TotalPnL      float64    `json:"totalPnl"`
	Fees          float64    `json:"fees"`
	NetInvested   float64    `json:"netInvested"` // cash paid in minus cash taken out
	Deployed      float64    `json:"deployed"`    // capital ever put to work, open or since closed
	TotalPnLPct   float64    `json:"totalPnlPct"`
	Warnings      []string   `json:"warnings"`
}

// lot is one unconsumed parcel. qty is signed: positive long, negative short.
// price already carries the trade's commission, so matching a lot yields P&L net
// of fees on both sides.
type lot struct {
	qty   float64
	price float64
}

// Build computes positions from the ledger using FIFO cost basis. prices maps a
// canonical symbol to its latest price; symbols missing from it are reported in
// Warnings and valued at their average cost.
func Build(trades []store.Trade, prices map[string]Quote) Summary {
	bySymbol := map[string][]store.Trade{}
	for _, t := range trades {
		bySymbol[t.Symbol] = append(bySymbol[t.Symbol], t)
	}

	var sum Summary
	for symbol, ts := range bySymbol {
		sort.Slice(ts, func(a, b int) bool { return ts[a].Time.Before(ts[b].Time) })
		p := buildOne(symbol, ts)

		q, ok := prices[symbol]
		switch {
		case ok && q.Price > 0:
			p.LastPrice, p.PriceTime = q.Price, q.Time
		case p.Qty != 0:
			p.LastPrice = p.AvgCost
			sum.Warnings = append(sum.Warnings, symbol+": güncel fiyat alınamadı, maliyet üzerinden değerlendi")
		}
		p.MarketValue = p.Qty * p.LastPrice
		p.UnrealizedPnL = p.MarketValue - p.CostBasis
		if p.CostBasis != 0 {
			p.UnrealizedPct = p.UnrealizedPnL / math.Abs(p.CostBasis) * 100
		}

		sum.RealizedPnL += p.RealizedPnL
		sum.Fees += p.Fees
		sum.Deployed += p.Deployed
		if p.Qty == 0 {
			p.UnrealizedPnL, p.UnrealizedPct, p.MarketValue = 0, 0, 0
			sum.Closed = append(sum.Closed, p)
			continue
		}
		sum.Positions = append(sum.Positions, p)
		sum.MarketValue += p.MarketValue
		sum.CostBasis += p.CostBasis
		sum.UnrealizedPnL += p.UnrealizedPnL
	}

	for _, t := range trades {
		if strings.EqualFold(t.Side, "buy") {
			sum.NetInvested += t.Qty*t.Price + t.Fee
		} else {
			sum.NetInvested -= t.Qty*t.Price - t.Fee
		}
	}
	sum.TotalPnL = sum.RealizedPnL + sum.UnrealizedPnL
	// Measure against every lira ever put to work, not just what is still open.
	// Using the open cost basis alone makes a fully closed book show 0% while
	// sitting on a real profit.
	if sum.Deployed > 0 {
		sum.TotalPnLPct = sum.TotalPnL / sum.Deployed * 100
	}

	for i := range sum.Positions {
		if sum.MarketValue != 0 {
			sum.Positions[i].WeightPct = sum.Positions[i].MarketValue / sum.MarketValue * 100
		}
	}
	sort.Slice(sum.Positions, func(a, b int) bool {
		return math.Abs(sum.Positions[a].MarketValue) > math.Abs(sum.Positions[b].MarketValue)
	})
	sort.Slice(sum.Closed, func(a, b int) bool { return sum.Closed[a].RealizedPnL > sum.Closed[b].RealizedPnL })
	if sum.Positions == nil {
		sum.Positions = []Position{}
	}
	if sum.Closed == nil {
		sum.Closed = []Position{}
	}
	return sum
}

// Quote is a symbol's latest price.
type Quote struct {
	Price float64
	Time  time.Time
}

func buildOne(symbol string, ts []store.Trade) Position {
	p := Position{Symbol: symbol, Trades: len(ts)}
	var lots []lot

	for _, t := range ts {
		qty := math.Abs(t.Qty)
		if qty == 0 {
			continue
		}
		signed := qty
		if !strings.EqualFold(t.Side, "buy") {
			signed = -qty
		}
		p.Fees += t.Fee

		// A buy's commission raises its effective cost; a sell's lowers its
		// effective proceeds. Folding it in here keeps realized P&L net of fees.
		unitFee := t.Fee / qty
		price := t.Price + unitFee
		if signed < 0 {
			price = t.Price - unitFee
		}

		remaining := signed
		for remaining != 0 && len(lots) > 0 && sign(lots[0].qty) != sign(remaining) {
			front := &lots[0]
			matched := math.Min(math.Abs(remaining), math.Abs(front.qty))
			if front.qty > 0 { // closing a long
				p.RealizedPnL += matched * (price - front.price)
			} else { // covering a short
				p.RealizedPnL += matched * (front.price - price)
			}
			front.qty -= sign(front.qty) * matched
			remaining -= sign(remaining) * matched
			if math.Abs(front.qty) < 1e-12 {
				lots = lots[1:]
			}
		}
		if remaining != 0 {
			lots = append(lots, lot{qty: remaining, price: price})
			p.Deployed += math.Abs(remaining) * price
		}
	}

	for _, l := range lots {
		p.Qty += l.qty
		p.CostBasis += l.qty * l.price
	}
	if math.Abs(p.Qty) < 1e-12 {
		p.Qty, p.CostBasis = 0, 0
	}
	if p.Qty != 0 {
		p.AvgCost = p.CostBasis / p.Qty
	}
	return p
}

func sign(x float64) float64 {
	if x < 0 {
		return -1
	}
	return 1
}
