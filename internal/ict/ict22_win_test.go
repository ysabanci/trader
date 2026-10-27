package ict

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"trader/internal/market"
)

// TestICT22Win is the pre-registered win-rate test of REFERANS.md: ICT22 with
// the previous day's point of control as its target, on 15m and 5m bars of
// BTC and ETH, against seven ways of raising the share of winners (W1–W7).
//
//	ICT22WIN=<dir> go test ./internal/ict -run TestICT22Win -v -timeout 60m
func TestICT22Win(t *testing.T) {
	dir := os.Getenv("ICT22WIN")
	if dir == "" {
		t.Skip("ICT22WIN yok")
	}
	devFrom := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	devTo := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	cut := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	syms := []string{"BTCUSDT", "ETHUSDT"}
	other := map[string]string{"BTCUSDT": "ETHUSDT", "ETHUSDT": "BTCUSDT"}
	frames := []struct {
		name   string
		d, htf time.Duration
	}{{"15m", 15 * time.Minute, time.Hour}, {"5m", 5 * time.Minute, 15 * time.Minute}}
	variants := []string{"taban", "W1 günlük yön", "W2 önemli likidite", "W3 SMT", "W4 onaylı giriş", "W5 başa baş stop", "W6 geniş stop", "W7 W1+W2"}

	five := map[string][]market.Candle{}
	profiles := map[string]map[string]profile22{}
	trend := map[string]func(int64) Dir{}
	for _, sym := range syms {
		all, err := loadChunks(filepath.Join(dir, sym+"-5m-*.json"))
		if err != nil {
			t.Fatalf("%s: %v", sym, err)
		}
		end := sort.Search(len(all), func(i int) bool { return !all[i].Time.Before(cut) })
		five[sym] = all[:end]
		profiles[sym] = dayProfiles(five[sym])
		days := nyDays(five[sym])
		trend[sym] = TrendAt(days, FindHTF(days, "1d", Defaults))
	}

	type key struct{ frame, variant string }
	got := map[key]map[string][]trade22{}
	ctl := map[key]map[string][]trade22{}
	for _, fr := range frames {
		series := map[string][]market.Candle{}
		for _, sym := range syms {
			series[sym] = five[sym]
			if fr.d != 5*time.Minute {
				series[sym] = aggregate(five[sym], fr.d)
			}
		}
		for _, sym := range syms {
			cs := series[sym]
			b := tape{cs: cs, d: int64(fr.d / time.Second)}
			ob := tape{cs: series[other[sym]], d: b.d}
			control := newControl22(cs, fr.d, devFrom, devTo, int64(len(sym))*7919+int64(fr.d))
			read := func(buffer float64) []Setup {
				o := ICT22Defaults
				o.Frame, o.MinR, o.Buffer = fr.htf, 1e-9, buffer
				var out []Setup
				for _, f := range FindICT22(cs, fr.d, o) {
					if f.Known < devFrom || f.Known >= devTo {
						continue
					}
					s, ok := vpVariant("S9 POC hedefi", f, profiles[sym])
					if !ok {
						continue
					}
					switch {
					case buffer != ICT22Defaults.Buffer:
						s.Model = "W6"
					case trend[sym](s.Known) == s.Dir && (f.Took == "PDH" || f.Took == "PDL" || f.Took == "PWH" || f.Took == "PWL"):
						s.Model = "W1W2"
					case trend[sym](s.Known) == s.Dir:
						s.Model = "W1"
					case f.Took == "PDH" || f.Took == "PDL" || f.Took == "PWH" || f.Took == "PWL":
						s.Model = "W2"
					}
					out = append(out, s)
				}
				return out
			}
			base := read(ICT22Defaults.Buffer)
			for _, v := range variants {
				var ss []Setup
				mode := SetupDefaults
				switch v {
				case "taban", "W5 başa baş stop":
					ss = clone(base)
				case "W1 günlük yön":
					ss = pick(base, func(s Setup) bool { return s.Model == "W1" || s.Model == "W1W2" })
				case "W2 önemli likidite":
					ss = pick(base, func(s Setup) bool { return s.Model == "W2" || s.Model == "W1W2" })
				case "W7 W1+W2":
					ss = pick(base, func(s Setup) bool { return s.Model == "W1W2" })
				case "W3 SMT":
					ss = pick(base, func(s Setup) bool { return smt(b, ob, s) })
				case "W4 onaylı giriş":
					ss = confirmed(b, base)
					mode.Entry = "close"
				case "W6 geniş stop":
					ss = read(0.5)
				}
				Follow(ss, cs, fr.d, mode)
				cc := control.make(ss, 5)
				Follow(cc, cs, fr.d, mode)
				if v == "W5 başa baş stop" {
					breakEven(b, ss, mode)
					breakEven(b, cc, mode)
				}
				k := key{fr.name, v}
				if got[k] == nil {
					got[k], ctl[k] = map[string][]trade22{}, map[string][]trade22{}
				}
				got[k][sym], ctl[k][sym] = trades22(ss, 0.0007), trades22(cc, 0.0007)
			}
		}
	}

	pooled := func(k key) ([]trade22, []trade22) {
		var p, c []trade22
		for _, s := range syms {
			p, c = append(p, got[k][s]...), append(c, ctl[k][s]...)
		}
		return p, c
	}
	winRate := func(ts []trade22) float64 {
		w := 0
		for _, x := range ts {
			if x.gross > 0 {
				w++
			}
		}
		return 100 * float64(w) / float64(max(len(ts), 1))
	}
	t.Logf("Her satır: işlem · isabet · ortalama R brüt / maliyetli · t · kontrol (maliyetli) · kontrol farkı t · toplam R")
	for _, fr := range frames {
		for _, v := range variants {
			k := key{fr.name, v}
			t.Logf("══ %s · %s", fr.name, v)
			for _, s := range syms {
				t.Logf("   %-9s %s", s, line22(got[k][s], ctl[k][s]))
			}
			p, c := pooled(k)
			t.Logf("   %-9s %s", "İKİSİ", line22(p, c))
			t.Logf("   %-9s %s", "", checks22(got[k], syms, p, c, 2))
		}
	}
	t.Logf("")
	t.Logf("Karar — tabana karşı: isabet farkı · ortalama R farkı (1 SH) · varlıklarda iyi")
	for _, fr := range frames {
		a := key{fr.name, "taban"}
		pa, _ := pooled(a)
		for _, v := range variants[1:] {
			bk := key{fr.name, v}
			pb, _ := pooled(bk)
			pos, both := 0, 0
			for _, s := range syms {
				if len(got[a][s]) > 0 && len(got[bk][s]) > 0 {
					both++
					if mean22(got[bk][s]) > mean22(got[a][s]) {
						pos++
					}
				}
			}
			dw := winRate(pb) - winRate(pa)
			diff := mean22(pb) - mean22(pa)
			se := math.Sqrt(var22(pa)/float64(max(len(pa), 1)) + var22(pb)/float64(max(len(pb), 1)))
			verdict := "iyileştirme değil"
			switch {
			case diff >= se && both == 2 && pos == 2:
				verdict = "GERÇEK İYİLEŞTİRME (isabet ve R)"
			case dw >= 3 && diff > -se:
				verdict = "isabeti artırıyor, R'yi bozmuyor"
			case dw >= 3:
				verdict = "isabet artıyor ama R kötüleşiyor"
			}
			t.Logf("   %-4s %-20s isabet %+5.1f puan · R %+.3f (1 SH %.3f) · iyi %d/%d · %s", fr.name, v, dw, diff, se, pos, both, verdict)
		}
	}
}

func clone(ss []Setup) []Setup { return append([]Setup(nil), ss...) }

func pick(ss []Setup, keep func(Setup) bool) []Setup {
	var out []Setup
	for _, s := range ss {
		if keep(s) {
			out = append(out, s)
		}
	}
	return out
}

// nyDays builds New York day candles, each ending at the next midnight there.
func nyDays(cs []market.Candle) []HTF {
	var out []HTF
	for _, c := range cs {
		ny := c.Time.In(newYork)
		start := time.Date(ny.Year(), ny.Month(), ny.Day(), 0, 0, 0, 0, newYork)
		if n := len(out); n > 0 && out[n-1].Time.Equal(start) {
			d := &out[n-1]
			d.High, d.Low = max(d.High, c.High), min(d.Low, c.Low)
			d.Close, d.Volume = c.Close, d.Volume+c.Volume
			continue
		}
		out = append(out, HTF{Candle: market.Candle{Time: start, Open: c.Open, High: c.High, Low: c.Low, Close: c.Close, Volume: c.Volume},
			End: start.AddDate(0, 0, 1)})
	}
	return out
}

// smt: the other market did not confirm the raid — over the raid bar and the
// two before it, it stayed inside the extreme of its own 24 bars before them.
func smt(b, ob tape, s Setup) bool {
	j := ob.at(s.Sweep)
	if j >= len(ob.cs) || ob.cs[j].Time.Unix() != s.Sweep || j < 27 {
		return false
	}
	if s.Dir == Down {
		now, before := math.Inf(-1), math.Inf(-1)
		for i := j - 2; i <= j; i++ {
			now = max(now, ob.cs[i].High)
		}
		for i := j - 26; i < j-2; i++ {
			before = max(before, ob.cs[i].High)
		}
		return now <= before
	}
	now, before := math.Inf(1), math.Inf(1)
	for i := j - 2; i <= j; i++ {
		now = min(now, ob.cs[i].Low)
	}
	for i := j - 26; i < j-2; i++ {
		before = min(before, ob.cs[i].Low)
	}
	return now >= before
}

// confirmed turns each formation into the confirmed entry: within 12 bars of
// it, the first bar that trades into the gap and closes outside it the
// trade's way. Entry at that close; the stop and target stay; R at least 1.
// The stop or the target reached first cancels it.
func confirmed(b tape, ss []Setup) []Setup {
	var out []Setup
	for _, s := range ss {
		i := b.at(s.Known)
		for k := i; k < len(b.cs) && k < i+12; k++ {
			c := b.cs[k]
			if (s.Dir == Down && (c.High >= s.Stop || c.Low <= s.Target)) || (s.Dir == Up && (c.Low <= s.Stop || c.High >= s.Target)) {
				break
			}
			var ok bool
			if s.Dir == Down {
				ok = c.High >= s.Bottom && c.Close < s.Bottom
			} else {
				ok = c.Low <= s.Top && c.Close > s.Top
			}
			if !ok {
				continue
			}
			x := s
			x.Known, x.Entry = b.t(k)+b.d, c.Close
			x.R = math.Abs(x.Target-x.Entry) / math.Abs(x.Entry-x.Stop)
			if x.R >= 1 {
				out = append(out, x)
			}
			break
		}
	}
	return out
}

// breakEven replays each filled trade with the stop moved to the entry once
// price has gone 1R its way. A bar that could have done two things does the
// worse: the stop before the target or the move; the move and a touch of the
// entry on one bar close the trade at zero. The fill bar only counts a stop.
func breakEven(b tape, ss []Setup, o SetupOptions) {
	for i := range ss {
		s := &ss[i]
		switch s.State {
		case "won", "lost", "closed":
		default:
			continue
		}
		up := s.Dir == Up
		risk := math.Abs(s.Entry - s.Stop)
		start := b.at(s.Filled)
		stop, moved := s.Stop, false
		for k := start; k < len(b.cs); k++ {
			c := b.cs[k]
			first := k == start && o.Entry != "close"
			stopHit := (up && c.Low <= stop) || (!up && c.High >= stop)
			hit := !first && ((up && c.High >= s.Target) || (!up && c.Low <= s.Target))
			oneR := !first && !moved && ((up && c.High >= s.Entry+risk) || (!up && c.Low <= s.Entry-risk))
			switch {
			case stopHit:
				s.Closed = b.t(k)
				if moved {
					s.State, s.Result = "closed", 0
				} else {
					s.State, s.Result = "lost", -1
				}
			case hit:
				s.State, s.Closed, s.Result = "won", b.t(k), s.R
			case oneR && ((up && c.Low <= s.Entry) || (!up && c.High >= s.Entry)):
				s.State, s.Closed, s.Result = "closed", b.t(k), 0
			case k-start >= o.Hold:
				s.State, s.Closed = "closed", b.t(k)
				if up {
					s.Result = (c.Close - s.Entry) / risk
				} else {
					s.Result = (s.Entry - c.Close) / risk
				}
			default:
				if oneR {
					stop, moved = s.Entry, true
				}
				continue
			}
			break
		}
	}
}
