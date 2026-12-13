package chartimg

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"testing"
	"time"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"

	"trader/internal/market"
)

// walk is a made-up market: a slow wave with noise, deterministic.
func walk(n int, start time.Time, bar time.Duration, from float64) []market.Candle {
	out := make([]market.Candle, n)
	p := from
	for i := range out {
		o := p
		p = o * (1 + 0.004*math.Sin(float64(i)/9) + 0.002*math.Sin(float64(i)*1.7))
		hi := math.Max(o, p) * (1 + 0.0015*math.Abs(math.Sin(float64(i)*3.1)))
		lo := math.Min(o, p) * (1 - 0.0015*math.Abs(math.Cos(float64(i)*2.3)))
		out[i] = market.Candle{Time: start.Add(time.Duration(i) * bar), Open: o, High: hi, Low: lo, Close: p, Volume: 50 + 40*math.Abs(math.Sin(float64(i)/5))}
	}
	return out
}

func TestRenderIsAPictureOfTheRightSize(t *testing.T) {
	ist, _ := time.LoadLocation("Europe/Istanbul")
	start := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		iv   market.Interval
		bar  time.Duration
		n    int
	}{
		{"5m", market.Min5, 5 * time.Minute, 120},
		{"1h", market.Hour1, time.Hour, 120},
		{"1d", market.Day1, 24 * time.Hour, 160},
		{"tek mum", market.Hour4, 4 * time.Hour, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, err := Render(Spec{Symbol: "BTCUSDT", Interval: c.iv, Source: "Binance", Candles: walk(c.n, start, c.bar, 89000), Digits: 2, Loc: ist})
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			if r := img.Bounds(); r.Dx() != Width || r.Dy() != Height {
				t.Fatalf("boyut %v", r)
			}
			if dir := os.Getenv("CHARTIMG_OUT"); dir != "" {
				_ = os.WriteFile(dir+"/"+c.name+".png", b, 0o644)
			}
		})
	}
}

func TestRenderRefusesNoCandles(t *testing.T) {
	if _, err := Render(Spec{Symbol: "X"}); err == nil {
		t.Fatal("boş mum listesi kabul edildi")
	}
}

// The font is cut down to what the chart writes; everything it writes must
// still be in it, or the picture shows empty boxes.
func TestFontHasEveryLetterTheChartWrites(t *testing.T) {
	for name, data := range map[string][]byte{"regular": interRegular, "semibold": interSemiBold} {
		f, err := opentype.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		var buf sfnt.Buffer
		for _, r := range "0123456789.,:+-%()· ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyzÇçĞğİıÖöŞşÜü–—°" {
			if i, err := f.GlyphIndex(&buf, r); err != nil || i == 0 {
				t.Errorf("%s: %q yok", name, r)
			}
		}
	}
}

func TestPrice(t *testing.T) {
	for _, c := range []struct {
		v    float64
		d    int
		want string
	}{
		{89920.114, 2, "89,920.11"},
		{1234567.5, 1, "1,234,567.5"},
		{999, 0, "999"},
		{-1234.5, 2, "-1,234.50"},
		{-0.001, 2, "0.00"},
		{0.0000123456, 8, "0.00001235"},
	} {
		if got := Price(c.v, c.d); got != c.want {
			t.Errorf("Price(%v, %d) = %q, istenen %q", c.v, c.d, got, c.want)
		}
	}
}

func TestNiceStep(t *testing.T) {
	for raw, want := range map[float64]float64{0.9: 1, 140: 100, 260: 200, 600: 500, 8: 10, 0.0031: 0.002} {
		if got := niceStep(raw); math.Abs(got-want) > 1e-12 {
			t.Errorf("niceStep(%v) = %v, istenen %v", raw, got, want)
		}
	}
}

func BenchmarkRender(b *testing.B) {
	cs := walk(120, time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC), 5*time.Minute, 89000)
	for b.Loop() {
		if _, err := Render(Spec{Symbol: "BTCUSDT", Interval: market.Min5, Source: "Binance", Candles: cs, Digits: 2}); err != nil {
			b.Fatal(err)
		}
	}
}
