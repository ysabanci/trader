// Package chartimg draws a candlestick chart as a PNG, in the panel's own look,
// for the places that cannot run the panel itself: a reply in Telegram.
//
// It is drawn by hand on an image.RGBA rather than by a charting library:
// candles, grid and axes are all axis-aligned, so whole-pixel rectangles
// give a sharp picture without a rasteriser, and the only thing borrowed is
// text — Inter, the panel's face, cut down to Latin and Turkish (fonts/).
package chartimg

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"trader/internal/market"
)

//go:embed fonts/Inter-Regular.ttf
var interRegular []byte

//go:embed fonts/Inter-SemiBold.ttf
var interSemiBold []byte

// Spec is a chart to draw.
type Spec struct {
	Symbol   string          // as the panel names it: BTCUSDT
	Interval market.Interval // the bars' timeframe
	Source   string          // where the bars come from: Binance
	Candles  []market.Candle // oldest first
	Digits   int             // decimal places of a price
	Loc      *time.Location  // the time axis's zone; nil is UTC
	English  bool            // the months and the legend's letters, the only words in it
	Theme    *Theme          // the account's look; nil is Default
}

// The picture is sized for a phone: Telegram shows a photo across the
// screen, so the text is set larger than the panel's to read at that width.
const (
	Width  = 1200
	Height = 700

	axisW = 116 // the price axis on the right
	headH = 78  // symbol and the last bar's prices
	timeH = 36  // the time axis
	inset = 18  // space above the highest and below the lowest price
	right = 4   // empty bars after the last, as the panel keeps them
	round = 20  // the chart's upper corners, a block on the page as in the panel
	label = 7   // a label's round ends
)

type faces struct {
	axis, head, title, tag, mark font.Face
}

var (
	faceOnce sync.Once
	face     faces
	faceErr  error
)

func loadFaces() (faces, error) {
	faceOnce.Do(func() {
		reg, err := opentype.Parse(interRegular)
		if err != nil {
			faceErr = err
			return
		}
		semi, err := opentype.Parse(interSemiBold)
		if err != nil {
			faceErr = err
			return
		}
		mk := func(f *opentype.Font, size float64) font.Face {
			if faceErr != nil {
				return nil
			}
			fc, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
			if err != nil {
				faceErr = err
			}
			return fc
		}
		face = faces{
			axis:  mk(reg, 16),
			head:  mk(reg, 18),
			title: mk(semi, 26),
			tag:   mk(semi, 16),
			mark:  mk(semi, 84),
		}
	})
	return face, faceErr
}

// Render draws the chart and encodes it as a PNG.
func Render(s Spec) ([]byte, error) {
	img, err := Draw(s)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Draw draws the chart.
func Draw(s Spec) (*image.RGBA, error) {
	if len(s.Candles) == 0 {
		return nil, errors.New("çizilecek mum yok")
	}
	f, err := loadFaces()
	if err != nil {
		return nil, fmt.Errorf("yazı tipi: %w", err)
	}
	loc := s.Loc
	if loc == nil {
		loc = time.UTC
	}
	th := Default
	if s.Theme != nil {
		th = *s.Theme
	}
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	fill(img, img.Rect, th.Page)
	fillRound(img, image.Rect(0, headH, Width, Height), [4]float64{round, round}, th.Ground)

	cs := s.Candles
	plot := image.Rect(0, headH, Width-axisW, Height-timeH)
	spacing := float64(plot.Dx()) / float64(len(cs)+right)
	body := int(math.Max(1, math.Round(spacing*0.72)))
	if body > 2 && body%2 == 0 {
		body-- // odd, so the wick runs down the middle
	}
	xOf := func(i int) int { return plot.Min.X + int(math.Round(spacing*(float64(i)+0.5))) }

	lo, hi := cs[0].Low, cs[0].High
	maxVol := 0.0
	for _, c := range cs {
		lo, hi = math.Min(lo, c.Low), math.Max(hi, c.High)
		maxVol = math.Max(maxVol, c.Volume)
	}
	if hi <= lo {
		hi, lo = hi*1.005+1e-9, lo*0.995-1e-9
	}
	top, bottom := float64(plot.Min.Y+inset), float64(plot.Max.Y-inset)
	yOf := func(p float64) int { return int(math.Round(top + (hi-p)/(hi-lo)*(bottom-top))) }
	priceAt := func(y float64) float64 { return hi - (y-top)/(bottom-top)*(hi-lo) }

	// The price grid: a round step that gives five to eight lines. The panel has
	// none unless it is asked for; nobody can point at a price in a picture, so a
	// faint one stays here.
	grid := withAlpha(th.Grid, 0.55)
	pLo, pHi := priceAt(float64(plot.Max.Y)), priceAt(float64(plot.Min.Y))
	step := niceStep((pHi - pLo) / 7)
	digits := max(s.Digits, decimals(step))
	var ticks []float64
	for p := math.Ceil(pLo/step) * step; p <= pHi; p += step {
		ticks = append(ticks, p)
	}
	for _, p := range ticks {
		blend(img, image.Rect(plot.Min.X, yOf(p), plot.Max.X, yOf(p)+1), grid)
	}

	// The time grid and its labels, worked out before anything is painted
	// over the vertical lines.
	labels := timeLabels(cs, s.Interval, spacing, loc, s.English)
	for _, l := range labels {
		blend(img, image.Rect(xOf(l.i), plot.Min.Y, xOf(l.i)+1, plot.Max.Y), grid)
	}

	// The watermark: what the chart is, large and faint, as TradingView sets it.
	mark := s.Symbol
	if s.Interval != "" {
		mark += " · " + string(s.Interval)
	}
	mw := textW(f.mark, mark)
	drawText(img, f.mark, plot.Min.X+(plot.Dx()-mw)/2, plot.Min.Y+plot.Dy()/2+30, mark, withAlpha(th.Ink, 0.05))

	// Volume along the bottom fifth, behind the candles.
	if maxVol > 0 {
		volH := float64(plot.Dy()) * 0.15
		for i, c := range cs {
			h := int(math.Round(c.Volume / maxVol * volH))
			if h < 1 {
				continue
			}
			col := th.Up
			if c.Close < c.Open {
				col = th.Down
			}
			x := xOf(i) - body/2
			blend(img, image.Rect(x, plot.Max.Y-h, x+body, plot.Max.Y), withAlpha(col, 0.17))
		}
	}

	// Candles.
	for i, c := range cs {
		col, edge := th.CandleUp, th.EdgeUp
		hollow := th.Hollow
		if c.Close < c.Open {
			col, edge, hollow = th.CandleDown, th.EdgeDown, false
		}
		x := xOf(i)
		vlineRect(img, x, yOf(c.High), yOf(c.Low)+1, edge)
		yo, yc := yOf(c.Open), yOf(c.Close)
		box := image.Rect(x-body/2, min(yo, yc), x-body/2+body, max(yo, yc)+1)
		if hollow {
			col, edge = th.Ground, th.Up
		}
		fill(img, box, edge)
		if in := box.Inset(1); col != edge && !in.Empty() {
			fill(img, in, col)
		}
	}

	// Frame: the axes' edges.
	vlineRect(img, plot.Max.X, plot.Min.Y, Height, th.Border)
	hlineRect(img, 0, Width, plot.Max.Y, th.Border)

	// Price labels, then the last price's line and tag over them; a label
	// the tag would cover is left out rather than half shown.
	last := cs[len(cs)-1]
	ly := yOf(last.Close)
	const tagH = 26
	for _, p := range ticks {
		y := yOf(p)
		if y < plot.Min.Y+8 || y > plot.Max.Y-8 || abs(y-ly) < tagH {
			continue
		}
		drawText(img, f.axis, plot.Max.X+12, baseline(f.axis, y), Price(p, digits), th.Ink2)
	}
	for x := plot.Min.X; x < plot.Max.X; x += 6 {
		hlineRect(img, x, min(x+3, plot.Max.X), ly, th.Last)
	}
	tagText := Price(last.Close, s.Digits)
	// Its box ends just past the price, round there as the chart's labels are.
	tag := image.Rect(plot.Max.X, ly-tagH/2, min(Width-4, plot.Max.X+12+textW(f.tag, tagText)+10), ly-tagH/2+tagH)
	fillRound(img, tag, [4]float64{0, label, label, 0}, th.Last)
	drawText(img, f.tag, plot.Max.X+12, baseline(f.tag, ly), tagText, th.OnLast)

	// Time labels.
	prevRight := -1 << 30
	for _, l := range labels {
		w := textW(f.axis, l.text)
		x := xOf(l.i) - w/2
		if x < plot.Min.X+4 || x+w > plot.Max.X-4 || x < prevRight+14 {
			continue
		}
		col := th.Ink2
		if l.strong {
			col = th.Ink
		}
		drawText(img, f.axis, x, baseline(f.axis, plot.Max.Y+timeH/2), l.text, col)
		prevRight = x + w
	}

	// Header: the symbol, its timeframe and source; the last bar's prices
	// and its change from the bar before, as the panel's legend writes them.
	x := drawText(img, f.title, 18, 34, s.Symbol, th.Ink)
	sub := []string{}
	if s.Interval != "" {
		sub = append(sub, string(s.Interval))
	}
	if s.Source != "" {
		sub = append(sub, s.Source)
	}
	if len(sub) > 0 {
		drawText(img, f.head, x+10, 34, "· "+strings.Join(sub, " · "), th.Muted)
	}
	when := last.Time.In(loc)
	stamp := fmt.Sprintf("%d %s %d", when.Day(), month(when.Month(), s.English), when.Year())
	if s.Interval.Duration() < 24*time.Hour { // a day's bar has no hour worth writing
		stamp += fmt.Sprintf(" · %s (%s)", when.Format("15:04"), zoneName(when))
	}
	drawText(img, f.head, plot.Max.X-textW(f.head, stamp), 34, stamp, th.Muted)

	prev := last.Open
	if len(cs) > 1 {
		prev = cs[len(cs)-2].Close
	}
	chg := last.Close - prev
	chgCol := th.Up
	if chg < 0 {
		chgCol = th.Down
	}
	names := [4]string{"A", "Y", "D", "K"} // the panel's legend, in the reader's language
	if s.English {
		names = [4]string{"O", "H", "L", "C"}
	}
	x = 18
	for i, v := range [4]float64{last.Open, last.High, last.Low, last.Close} {
		x = drawText(img, f.head, x, 64, names[i], th.Muted)
		x = drawText(img, f.head, x+4, 64, Price(v, s.Digits), chgCol) + 16
	}
	pct := 0.0
	if prev != 0 {
		pct = chg / prev * 100
	}
	drawText(img, f.head, x, 64, fmt.Sprintf("%s (%s%%)", signed(Price(chg, s.Digits)), signed(fmt.Sprintf("%.2f", pct))), chgCol)
	return img, nil
}

/* ── time axis ─────────────────────────────────────────────────────────── */

type timeLabel struct {
	i      int
	text   string
	strong bool // a new day, month or year: brighter
}

var monthTR = [12]string{"Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"}

func month(m time.Month, english bool) string {
	if english {
		return m.String()[:3]
	}
	return monthTR[m-1]
}

// steps are the spacings a time label can take, smallest first.
var steps = []struct {
	d      time.Duration
	months int
}{
	{time.Minute, 0}, {5 * time.Minute, 0}, {15 * time.Minute, 0}, {30 * time.Minute, 0},
	{time.Hour, 0}, {2 * time.Hour, 0}, {3 * time.Hour, 0}, {4 * time.Hour, 0}, {6 * time.Hour, 0}, {12 * time.Hour, 0},
	{24 * time.Hour, 0}, {48 * time.Hour, 0}, {7 * 24 * time.Hour, 0}, {14 * 24 * time.Hour, 0},
	{0, 1}, {0, 3}, {0, 6}, {0, 12},
}

// timeLabels puts a label where the bars cross a round time — every hour,
// every day, every month — at a spacing that leaves room for the text.
func timeLabels(cs []market.Candle, iv market.Interval, spacing float64, loc *time.Location, english bool) []timeLabel {
	bar := iv.Duration()
	if bar <= 0 && len(cs) > 1 {
		bar = cs[1].Time.Sub(cs[0].Time)
	}
	if bar <= 0 {
		return nil
	}
	const room = 96.0 // px a label needs
	pick := steps[len(steps)-1]
	for _, st := range steps {
		span := st.d
		if st.months > 0 {
			span = time.Duration(st.months) * 30 * 24 * time.Hour
		}
		if span < bar {
			continue
		}
		if float64(span)/float64(bar)*spacing >= room {
			pick = st
			break
		}
	}
	key := func(t time.Time) int64 {
		lt := t.In(loc)
		switch {
		case pick.months > 0:
			return int64(lt.Year()*12+int(lt.Month())-1) / int64(pick.months)
		case pick.d >= 24*time.Hour:
			y, m, d := lt.Date()
			days := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
			if pick.d == 7*24*time.Hour || pick.d == 14*24*time.Hour {
				days += 3 // weeks start on Monday: 1970-01-01 was a Thursday
			}
			return days / int64(pick.d/(24*time.Hour))
		default:
			_, off := lt.Zone()
			return (lt.Unix() + int64(off)) / int64(pick.d/time.Second)
		}
	}
	var out []timeLabel
	for i := 1; i < len(cs); i++ {
		if key(cs[i].Time) == key(cs[i-1].Time) {
			continue
		}
		a, b := cs[i-1].Time.In(loc), cs[i].Time.In(loc)
		l := timeLabel{i: i}
		switch {
		case a.Year() != b.Year():
			l.text, l.strong = fmt.Sprint(b.Year()), true
		case a.Month() != b.Month() && (pick.months > 0 || pick.d >= 24*time.Hour):
			l.text, l.strong = month(b.Month(), english), true
		case a.YearDay() != b.YearDay() && pick.months == 0:
			l.text, l.strong = fmt.Sprintf("%d %s", b.Day(), month(b.Month(), english)), pick.d < 24*time.Hour
		case pick.months > 0:
			l.text = month(b.Month(), english)
		default:
			l.text = b.Format("15:04")
		}
		out = append(out, l)
	}
	return out
}

func zoneName(t time.Time) string {
	name, off := t.Zone()
	if off == 0 {
		return "UTC"
	}
	if name != "" && !strings.ContainsAny(name, "+-0123456789") {
		return name
	}
	h, m := off/3600, (off%3600)/60
	if m != 0 {
		return fmt.Sprintf("UTC%+d:%02d", h, abs(m))
	}
	return fmt.Sprintf("UTC%+d", h)
}

/* ── numbers ───────────────────────────────────────────────────────────── */

// Price writes a price as the panel's axis does: grouped thousands, fixed
// places — 89,920.11.
func Price(v float64, digits int) string {
	digits = max(0, min(digits, 10))
	s := fmt.Sprintf("%.*f", digits, math.Abs(v))
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	if v < 0 && strings.Trim(s, "0.") != "" {
		b.WriteByte('-')
	}
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if frac != "" {
		b.WriteByte('.')
		b.WriteString(frac)
	}
	return b.String()
}

func signed(s string) string {
	if strings.HasPrefix(s, "-") || strings.Trim(s, "0.,") == "" {
		return s
	}
	return "+" + s
}

// niceStep rounds a raw spacing to 1, 2 or 5 times a power of ten.
func niceStep(raw float64) float64 {
	if raw <= 0 || math.IsNaN(raw) || math.IsInf(raw, 0) {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(raw)))
	switch n := raw / p; {
	case n < 1.5:
		return p
	case n < 3.5:
		return 2 * p
	case n < 7.5:
		return 5 * p
	default:
		return 10 * p
	}
}

// decimals is the places a grid step needs to be written exactly.
func decimals(step float64) int {
	for d := 0; d < 10; d++ {
		if math.Abs(step*math.Pow(10, float64(d))-math.Round(step*math.Pow(10, float64(d)))) < 1e-6 {
			return d
		}
	}
	return 10
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

/* ── painting ──────────────────────────────────────────────────────────── */

func rgb(v uint32) color.RGBA {
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff}
}

func withAlpha(c color.RGBA, a float64) color.NRGBA {
	return color.NRGBA{c.R, c.G, c.B, uint8(math.Round(a * 255))}
}

func fill(img *image.RGBA, r image.Rectangle, c color.Color) {
	draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
}

func blend(img *image.RGBA, r image.Rectangle, c color.Color) {
	draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Over)
}

// fillRound fills r with its corners rounded, from the upper left clockwise; 0 is
// square. The rim of a corner is mixed with what is under it.
func fillRound(img *image.RGBA, r image.Rectangle, corner [4]float64, c color.RGBA) {
	type rim struct {
		x, y  int
		under color.RGBA
		share float64 // of the pixel, inside the box
	}
	var rims []rim
	for i, rad := range corner {
		n := int(math.Ceil(rad))
		for dy := range n {
			for dx := range n {
				share := rad - math.Hypot(rad-float64(dx)-0.5, rad-float64(dy)-0.5) + 0.5
				if share >= 1 {
					continue
				}
				x, y := r.Min.X+dx, r.Min.Y+dy
				if i == 1 || i == 2 {
					x = r.Max.X - 1 - dx
				}
				if i >= 2 {
					y = r.Max.Y - 1 - dy
				}
				rims = append(rims, rim{x, y, img.RGBAAt(x, y), max(0, share)})
			}
		}
	}
	fill(img, r, c)
	mix := func(a, b uint8, k float64) uint8 { return uint8(math.Round(float64(a)*k + float64(b)*(1-k))) }
	for _, p := range rims {
		img.SetRGBA(p.x, p.y, color.RGBA{mix(c.R, p.under.R, p.share), mix(c.G, p.under.G, p.share), mix(c.B, p.under.B, p.share), 0xff})
	}
}

func hlineRect(img *image.RGBA, x0, x1, y int, c color.Color) {
	fill(img, image.Rect(x0, y, x1, y+1), c)
}

func vlineRect(img *image.RGBA, x, y0, y1 int, c color.Color) {
	fill(img, image.Rect(x, y0, x+1, y1), c)
}

// drawText writes s with its baseline at y and returns where it ended.
func drawText(img *image.RGBA, f font.Face, x, y int, s string, c color.Color) int {
	d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, y)}
	d.DrawString(s)
	return d.Dot.X.Round()
}

func textW(f font.Face, s string) int { return font.MeasureString(f, s).Round() }

// baseline is where text goes for its capitals to be centred on y.
func baseline(f font.Face, y int) int {
	m := f.Metrics()
	ch := m.CapHeight
	if ch <= 0 {
		ch = m.Ascent * 7 / 10
	}
	return y + ch.Round()/2
}
