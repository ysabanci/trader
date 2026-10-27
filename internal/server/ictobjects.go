package server

import (
	"strings"
	"time"

	"trader/internal/ict"
	"trader/internal/market"
)

// ictObjects reads the ICT objects off the chart's bars — as ICT defines them
// and REFERANS.md measured them — and keeps what the chart can still show:
// the latest few structure shifts; liquidity standing, or taken in the two
// days before at (a sweep the chart marks); order blocks not closed through;
// and, an hour and up, the optimal trade entries still standing — below the
// hour the measurement found them no better than chance.
func ictObjects(cs []market.Candle, d time.Duration, canon string, at time.Time) ([]ict.Shift, []ict.Liquidity, []ict.OrderBlock, []ict.OTE) {
	// The Asian and London ranges are liquidity where sessions mean
	// something: everything but the crypto coins, which trade alike all day.
	sessions := !strings.HasPrefix(canon, "binance:") || strings.HasPrefix(canon, "binance:PAXG") || strings.HasPrefix(canon, "binance:EUR")
	mss := ict.FindShifts(cs, d, sessions)
	if len(mss) > 5 {
		mss = mss[len(mss)-5:]
	}
	since := at.Add(-48 * time.Hour).Unix()
	liq := []ict.Liquidity{}
	for _, l := range ict.FindLiquidity(cs, d) {
		if l.TakenAt == 0 || l.TakenAt >= since {
			liq = append(liq, l)
		}
	}
	blocks, entries := ict.FindOrderBlocks(cs, d)
	obs := []ict.OrderBlock{}
	for _, b := range blocks {
		if b.Broken == 0 {
			obs = append(obs, b)
		}
	}
	ote := []ict.OTE{}
	if d >= time.Hour {
		for _, o := range entries {
			if o.End == 0 {
				ote = append(ote, o)
			}
		}
	}
	return mss, liq, obs, ote
}
