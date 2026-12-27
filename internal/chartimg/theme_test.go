package chartimg

import (
	"os"
	"testing"

	"time"
	"trader/internal/market"
)

func themesCSS(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../web/themes.css")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The picture is one more page of the panel: its colours are the themes' own.
func TestThemesAreThePanels(t *testing.T) {
	all := Themes(themesCSS(t))
	if got := all["grafit"]; got != Default {
		t.Errorf("varsayılan web/themes.css'teki Grafit değil:\n%+v\n%+v", got, Default)
	}
	for _, name := range []string{"kagit", "tradingview", "kontrast", "oled", "sepya"} {
		if _, ok := all[name]; !ok {
			t.Errorf("%s okunmadı", name)
		}
		if blue, ok := all[name+"/blue"]; !ok || blue.Up == all[name].Up || blue.Ground != all[name].Ground {
			t.Errorf("%s mavi · turuncu: %+v", name, blue)
		}
	}
	if len(all) != 32 {
		t.Errorf("%d tema, 16'sı ve mavi halleri bekleniyordu", len(all))
	}
}

func TestThemesSkipsWhatItCannotRead(t *testing.T) {
	if got := Themes([]byte(`:root{} [data-theme="yarim"] { --bg: #000000; }`)); len(got) != 0 {
		t.Errorf("yarım tema alındı: %v", got)
	}
}

// A theme's ground is the picture's: the heading on the page's tone, the chart a
// block on it with round upper corners, the last price's tag round on its right.
func TestPictureWearsTheTheme(t *testing.T) {
	cs := walk(120, time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC), time.Hour, 89000)
	for name, th := range Themes(themesCSS(t)) {
		img, err := Draw(Spec{Symbol: "BTCUSDT", Interval: market.Hour1, Candles: cs, Digits: 2, Theme: &th})
		if err != nil {
			t.Fatal(err)
		}
		if got := img.RGBAAt(Width/2, 2); got != th.Page {
			t.Errorf("%s: başlığın zemini %v", name, got)
		}
		if got := img.RGBAAt(0, headH); got == th.Ground && th.Ground != th.Page {
			t.Errorf("%s: grafiğin köşesi dik", name)
		}
		if got := img.RGBAAt(round+2, headH+2); got != th.Ground {
			t.Errorf("%s: grafiğin zemini %v", name, got)
		}
	}
}
