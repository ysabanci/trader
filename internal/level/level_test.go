package level

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

func utc(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, time.UTC)
}

func near(a, b, by float64) bool { return math.Abs(a-b) <= by }

// The days the release came with can be read, are the broker's, and none is a leap
// from the one before that Run would not believe.
func TestTheReleasesDays(t *testing.T) {
	l := New()
	if len(l.k) < 269 {
		t.Fatalf("%d gün", len(l.k))
	}
	if first := time.Unix(l.starts[0], 0).UTC(); !first.Equal(utc(2025, 12, 11, 22, 0)) {
		t.Errorf("ilk gün %s", first)
	}
	for i := 1; i < len(l.k); i++ {
		was, now := time.Unix(l.starts[i-1], 0), time.Unix(l.starts[i], 0)
		if !after(was).Equal(now) {
			t.Errorf("%s gününden sonra %s geliyor, %s beklenirdi", was.UTC(), now.UTC(), after(was))
		}
		if step := l.k[i]/l.k[i-1] - 1; math.Abs(step) > maxStep {
			t.Errorf("%s: %.4f", now.UTC(), step)
		}
	}
}

func TestAPriceTakesItsDaysFactor(t *testing.T) {
	l := &Levels{}
	l.Set(utc(2026, 12, 27, 22, 0), 0.9985) // Monday 28 December, open since Sunday's 17:00
	l.Set(utc(2026, 12, 23, 22, 0), 0.9982) // Thursday the 24th
	for _, c := range []struct {
		at   time.Time
		want float64
	}{
		{utc(2026, 12, 24, 12, 0), 0.9982},
		{utc(2026, 12, 26, 12, 0), 0.9982}, // shut: where it closed
		{utc(2026, 12, 27, 21, 59), 0.9982},
		{utc(2026, 12, 27, 22, 0), 0.9985},
		{utc(2027, 1, 5, 12, 0), 0.9985},
		{utc(2026, 1, 5, 12, 0), 0.9982}, // before the first day
	} {
		if got := l.At(Gold, c.at); got != c.want {
			t.Errorf("%s: %v, %v bekleniyordu", c.at, got, c.want)
		}
	}
	if got := l.At("binancef:XAGUSDT", utc(2026, 12, 28, 12, 0)); got != 1 {
		t.Errorf("gümüş: %v", got)
	}
	if got := (*Levels)(nil).Price(Gold, utc(2026, 12, 28, 12, 0), 3600.12); got != 3600.12 {
		t.Errorf("seviyesiz: %v", got)
	}
	cs := []market.Candle{{Time: utc(2026, 12, 24, 12, 0), Open: 3600, High: 3610, Low: 3590, Close: 3605, Volume: 7}, {Time: utc(2026, 12, 28, 12, 0), Open: 3600, High: 3600, Low: 3600, Close: 3600}}
	l.Candles(Gold, cs)
	if c := cs[0]; c.Open != 3593.52 || c.High != 3603.50 || c.Low != 3583.54 || c.Close != 3598.51 || c.Volume != 7 {
		t.Errorf("mum %+v", c)
	}
	if cs[1].Close != 3594.6 {
		t.Errorf("sonraki günün mumu %+v", cs[1])
	}
}

// world is a week of gold as the exchanges tell it: the indices at spot, moving ten
// ten-thousandths a quarter hour while it trades and hardly at all while it is shut,
// and the contract over them by premium, trading on through every hour and wandering
// off by itself while there is no spot to hold it.
type world struct {
	premium float64
	shut    func(t time.Time) bool
	down    map[string]bool // by a part of the address
	asked   int
}

func (w *world) spot(t time.Time) float64 { return 3600 }
func (w *world) move(t time.Time) float64 {
	if w.shut(t) {
		return 0.2
	}
	return 3.6
}
func (w *world) own(t time.Time) float64 {
	if w.shut(t) {
		return 3600*w.premium + 9
	}
	return 3600 * w.premium
}

const usdt = 0.999

func (w *world) raw(_ context.Context, from, to time.Time) ([]market.Candle, error) {
	var out []market.Candle
	for t := from; t.Before(to); t = t.Add(15 * time.Minute) {
		out = append(out, market.Candle{Time: t, Close: w.own(t)})
	}
	return out, nil
}

// get answers as each exchange does.
func (w *world) get(_ context.Context, url string) ([]byte, error) {
	w.asked++
	for part := range w.down {
		if strings.Contains(url, part) {
			return nil, errors.New("cevap yok")
		}
	}
	var from, to int64
	arg := func(name string) (n int64) {
		_, rest, _ := strings.Cut(url, name+"=")
		fmt.Sscan(strings.SplitN(rest, "&", 2)[0], &n)
		return n
	}
	each := func(fn func(t time.Time)) {
		for t := time.Unix(from, 0).UTC().Truncate(15 * time.Minute); t.Unix() < to; t = t.Add(15 * time.Minute) {
			if t.Unix() >= from {
				fn(t)
			}
		}
	}
	s := func(v float64) string { return fmt.Sprintf("%.2f", v) }
	list := [][]any{}
	quoted := func(rate float64) {
		each(func(t time.Time) {
			p, m := w.spot(t)/rate, w.move(t)/2
			list = append(list, []any{fmt.Sprint(t.UnixMilli()), s(p), s(p + m), s(p - m), s(p)})
		})
	}
	switch {
	case strings.Contains(url, "kraken"):
		from, to = arg("from"), arg("to")
		var cs []map[string]any
		each(func(t time.Time) {
			p, m := w.spot(t), w.move(t)/2
			cs = append(cs, map[string]any{"time": t.UnixMilli(), "open": s(p), "high": s(p + m), "low": s(p - m), "close": s(p), "volume": "0"})
		})
		return json.Marshal(map[string]any{"candles": cs, "more_candles": false})
	case strings.Contains(url, "binance"):
		from, to = arg("startTime")/1000, arg("endTime")/1000+1
		quoted(usdt)
		for _, r := range list {
			var ms int64
			fmt.Sscan(r[0].(string), &ms)
			r[0] = ms // a number there
		}
		return json.Marshal(list)
	case strings.Contains(url, "bybit"):
		from, to = arg("start")/1000, arg("end")/1000+1
		quoted(usdt)
		return json.Marshal(map[string]any{"retCode": 0, "result": map[string]any{"list": list}})
	case strings.Contains(url, "okx"):
		from, to = arg("before")/1000+1, arg("after")/1000
		quoted(usdt)
		if len(list) > 100 {
			return nil, fmt.Errorf("%d mum istendi", len(list))
		}
		return json.Marshal(map[string]any{"code": "0", "data": list})
	case strings.Contains(url, "coinbase"):
		from, to = arg("start"), arg("end")+1
		var cs [][]float64
		each(func(t time.Time) {
			cs = append(cs, []float64{float64(t.Unix()), usdt - 0.0001, usdt + 0.0001, usdt, usdt, 12})
		})
		if len(cs) > 300 {
			return nil, fmt.Errorf("%d mum istendi", len(cs))
		}
		return json.Marshal(cs)
	}
	return nil, errors.New(url)
}

type kept map[int64]float64

func (k kept) Levels(string) (map[time.Time]float64, error) {
	out := map[time.Time]float64{}
	for s, f := range k {
		out[time.Unix(s, 0)] = f
	}
	return out, nil
}
func (k kept) SaveLevel(_ string, start time.Time, f float64, _ int) error {
	k[start.Unix()] = f
	return nil
}

// Christmas 2026: gold stopped early on the 24th, at 18:37 UTC, and opened again on
// the 27th at 23:00. The calendar knows nothing of the early end.
func christmas(t time.Time) bool {
	return keylevels.BrokerClosed(t) || !t.Before(utc(2026, 12, 24, 18, 30)) && t.Before(utc(2026, 12, 27, 23, 0))
}

func TestADaysFactorIsReadFromOpenHours(t *testing.T) {
	w := &world{premium: 1.0015, shut: christmas}
	l, keep := &Levels{}, kept{}
	l.Set(utc(2026, 12, 23, 22, 0), 0.9983)
	r := runner{l: l, raw: w.raw, keep: keep, get: w.get, now: func() time.Time { return utc(2026, 12, 27, 22, 0) }}

	r.step(t.Context())
	if len(keep) != 0 || w.asked != 0 {
		t.Fatalf("gün açılırken hemen soruldu: %v", keep)
	}
	r.now = func() time.Time { return utc(2026, 12, 27, 22, 1) }
	r.step(t.Context())
	if got := l.At(Gold, utc(2026, 12, 28, 9, 0)); !near(got, 1/1.0015, 1e-5) {
		t.Errorf("Noel'den sonraki gün ×%.6f, ×%.6f bekleniyordu", got, 1/1.0015)
	}
	if len(keep) != 1 || keep[utc(2026, 12, 27, 22, 0).Unix()] == 0 {
		t.Errorf("saklanan: %v", keep)
	}
	asked := w.asked
	r.now = func() time.Time { return utc(2026, 12, 28, 20, 0) }
	r.step(t.Context())
	if w.asked != asked {
		t.Error("gün içinde yeniden soruldu")
	}

	// After a stop of some days each of them gets its own.
	w.premium = 1.0012
	r.now = func() time.Time { return utc(2026, 12, 30, 22, 5) }
	r.step(t.Context())
	if len(keep) != 4 {
		t.Errorf("kaçan günler: %v", keep)
	}
	// A restart takes them back and asks for nothing.
	again := &Levels{}
	again.Set(utc(2026, 12, 23, 22, 0), 0.9983)
	if err := again.Load(keep); err != nil || again.At(Gold, utc(2026, 12, 30, 23, 0)) != l.At(Gold, utc(2026, 12, 30, 23, 0)) {
		t.Errorf("yeniden başlayınca %v %v", again.k, err)
	}
}

func TestADayThatCannotBeWorkedOut(t *testing.T) {
	for _, c := range []struct {
		name    string
		premium float64
		down    []string
		want    float64
	}{
		{"iki endeks yeter", 1.0015, []string{"bybit", "okx"}, 1 / 1.0015},
		{"tek endeks yetmez", 1.0015, []string{"binance", "bybit", "okx"}, 0.9983},
		{"dolar kuru yoksa yalnız Kraken kalır", 1.0015, []string{"coinbase"}, 0.9983},
		{"inanılmayacak bir çarpan alınmaz", 1.02, nil, 0.9983},
	} {
		w := &world{premium: c.premium, shut: christmas, down: map[string]bool{}}
		for _, d := range c.down {
			w.down[d] = true
		}
		l, keep := &Levels{}, kept{}
		l.Set(utc(2026, 12, 23, 22, 0), 0.9983)
		now := utc(2026, 12, 27, 22, 1)
		r := runner{l: l, raw: w.raw, keep: keep, get: w.get, now: func() time.Time { return now }}
		for i := range patience {
			if c.want == 0.9983 && len(keep) != 0 {
				t.Errorf("%s: %d. denemede vazgeçildi", c.name, i)
				break
			}
			r.step(t.Context())
			now = now.Add(time.Minute)
		}
		if got := l.At(Gold, utc(2026, 12, 28, 9, 0)); !near(got, c.want, 1e-5) || len(keep) != 1 {
			t.Errorf("%s: ×%.6f, ×%.6f bekleniyordu (%d gün)", c.name, got, c.want, len(keep))
		}
	}
}
