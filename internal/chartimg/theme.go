package chartimg

import (
	"image/color"
	"regexp"
	"strconv"
)

// Theme is what a chart wears of one of the panel's themes, by the names of
// web/themes.css: the page's tone behind the heading, the chart's own ground a
// tone over it, the text, the candles and the last price.
type Theme struct {
	Page, Ground, Grid, Border color.RGBA
	Ink, Ink2, Muted           color.RGBA
	Up, Down                   color.RGBA // what rose and what fell, in words
	CandleUp, CandleDown       color.RGBA
	EdgeUp, EdgeDown           color.RGBA
	Last, OnLast               color.RGBA
	// Hollow leaves the rising candles unfilled, for whoever chose them so.
	Hollow bool
}

// Default is the theme the panel opens in, Grafit: for a chat that speaks for no
// account, and for an account that has chosen none. theme_test.go holds it to
// web/themes.css.
var Default = Theme{
	Page: rgb(0x121315), Ground: rgb(0x1a1b1d), Grid: rgb(0x2d2e30), Border: rgb(0x2d2e30),
	Ink: rgb(0xefeff1), Ink2: rgb(0xa6a8aa), Muted: rgb(0x9c9ea0),
	Up: rgb(0x4fd1a6), Down: rgb(0xfe615f), CandleUp: rgb(0x4fd1a6), CandleDown: rgb(0xfe615f),
	EdgeUp: rgb(0x4fd1a6), EdgeDown: rgb(0xfe615f), Last: rgb(0xefeff1), OnLast: rgb(0x1a1b1d),
}

var (
	themeBlock = regexp.MustCompile(`(?s)([^{}]*)\{([^{}]*)\}`)
	themeName  = regexp.MustCompile(`\[data-theme="([a-z]+)"\]`)
	themeBlue  = regexp.MustCompile(`\[data-rise="blue"\]`)
	themeToken = regexp.MustCompile(`--([a-z0-9-]+):\s*#([0-9a-f]{6})\s*;`)
)

// Themes reads the panel's themes out of web/themes.css, by name; under
// "name/blue" is the same one with blue for up and orange for down. A theme that
// lacks a colour is left out.
func Themes(css []byte) map[string]Theme {
	out := map[string]Theme{}
	for _, m := range themeBlock.FindAllSubmatch(css, -1) {
		name := themeName.FindSubmatch(m[1])
		if name == nil {
			continue
		}
		key, blue := string(name[1]), themeBlue.Match(m[1])
		th := out[key] // a blue block says only what differs, and comes after them all
		if blue {
			key += "/blue"
		}
		seen := map[string]bool{}
		for _, t := range themeToken.FindAllSubmatch(m[2], -1) {
			v, err := strconv.ParseUint(string(t[2]), 16, 32)
			if at := th.token(string(t[1])); err == nil && at != nil {
				*at, seen[string(t[1])] = rgb(uint32(v)), true
			}
		}
		if blue || len(seen) == tokens {
			out[key] = th
		}
	}
	return out
}

// tokens is how many colours a chart takes from a theme.
const tokens = 15

// token is where the colour of that name goes, nil for one a chart has no use of.
func (t *Theme) token(name string) *color.RGBA {
	switch name {
	case "bg":
		return &t.Page
	case "chart-bg":
		return &t.Ground
	case "chart-grid":
		return &t.Grid
	case "chart-border":
		return &t.Border
	case "text":
		return &t.Ink
	case "chart-text":
		return &t.Ink2
	case "text-muted":
		return &t.Muted
	case "up":
		return &t.Up
	case "down":
		return &t.Down
	case "candle-up":
		return &t.CandleUp
	case "candle-down":
		return &t.CandleDown
	case "candle-edge-up":
		return &t.EdgeUp
	case "candle-edge-down":
		return &t.EdgeDown
	case "last-price":
		return &t.Last
	case "on-last":
		return &t.OnLast
	}
	return nil
}
