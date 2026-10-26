package ict

// Forming is the higher-timeframe candle still open, and what it would make
// of its frame's reading if it closed where it stands. Nothing in it is a
// fact: a daily MSS is a daily close through a swing, and until the day
// closes it is a candidate the next hour can take back. The chart draws it
// dashed and the card counts down to the close that decides it.
type Forming struct {
	Start int64   `json:"start"`
	End   int64   `json:"end"` // its nominal close
	Open  float64 `json:"open"`
	High  float64 `json:"high"`
	Low   float64 `json:"low"`
	Close float64 `json:"close"`
	// Break is a close beyond the swing the reading's next break needs.
	Break *Break `json:"break,omitempty"`
	// CRT is the forming candle sweeping one end of the last closed one and
	// standing back inside it.
	CRT *Range `json:"crt,omitempty"`
}

// Pending reads the forming candle f against the closed reading of its frame
// and the closed candles it was read from. Nil when nothing is forming.
func Pending(res Result, closed []HTF, f *HTF, frame string, o Options) *Forming {
	if f == nil {
		return nil
	}
	o = o.Clamp()
	out := &Forming{Start: f.Time.Unix(), End: f.End.Unix(), Open: f.Open, High: f.High, Low: f.Low, Close: f.Close}
	switch {
	case res.Above != nil && f.Close > res.Above.Price:
		b := newBreak(Up, res.Trend, res.Above.Price, res.Above.At, out.Start, f.Candle, res.ATR, o)
		out.Break = &b
	case res.Below != nil && f.Close < res.Below.Price:
		b := newBreak(Down, res.Trend, res.Below.Price, res.Below.At, out.Start, f.Candle, res.ATR, o)
		out.Break = &b
	}
	if len(closed) > 0 {
		if r, ok := crtOf(closed[len(closed)-1], *f, frame); ok {
			r.State = "forming"
			out.CRT = &r
		}
	}
	return out
}
