package store

import (
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"trader/internal/level"
)

// When gold's chart moved to spot, what stood on it moved along: each thing by the
// factor of the price it belongs to, and nothing of any other symbol.
func TestGoldMovesToSpot(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	thursday, monday := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	levels := &level.Levels{}
	levels.Set(time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC), 0.99)
	levels.Set(time.Date(2026, 12, 27, 22, 0, 0, 0, time.UTC), 0.98)

	run := func(q string, args ...any) {
		t.Helper()
		if _, err := s.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	points := func(at ...time.Time) string {
		var ps []map[string]any
		for _, x := range at {
			ps = append(ps, map[string]any{"time": x.Unix(), "price": 4000})
		}
		b, _ := json.Marshal(map[string]any{"points": ps, "style": map[string]any{"color": "#4c8dff", "width": 2}, "locked": true, "z": 3})
		return string(b)
	}
	draw := func(id, symbol, data string) {
		run(`INSERT INTO drawings (id, owner, symbol, tool, data, updated) VALUES (?, 'user:1', ?, 'trend', ?, 1)`, id, symbol, data)
	}
	asSent := func(data string) string { b, _ := json.Marshal(data); return string(b) } // the page's: JSON in a string
	draw("line", level.Gold, asSent(points(thursday, monday)))
	draw("plain", level.Gold, points(monday))
	draw("btc", "binance:BTCUSDT", points(thursday, monday))
	draw("odd", level.Gold, `{"points":[{"time":null,"price":4000}],"style":{}}`)
	run(`INSERT INTO snapshots (id, owner, name, symbol, interval, drawings, created) VALUES (1, 'user:1', 'x', ?, '1h', ?, 1)`,
		level.Gold, asSent("["+points(thursday)+"]"))
	alert := func(id int, symbol, kind string, price float64, geom, drawing string) {
		run(`INSERT INTO alerts (id, owner, symbol, kind, price, geom, drawing_id, created) VALUES (?, 'user:1', ?, ?, ?, ?, ?, 1)`, id, symbol, kind, price, geom, drawing)
	}
	alert(1, level.Gold, "price", 4000, "", "")
	alert(2, level.Gold, "price", 4000, "", "line") // hangs on the drawing: goes where it goes
	alert(3, level.Gold, "line", 0, geomOf([]AlertPoint{{Time: thursday.Unix(), Price: 4000}, {Time: monday.Unix(), Price: 4000}}), "line")
	alert(4, level.Gold, "level", 0, "", "")
	alert(5, "binance:BTCUSDT", "price", 4000, "", "")
	run(`INSERT INTO demo_orders (id, owner, symbol, side, type, lots, price, stop, target, status, created) VALUES
		(1, 'user:1', ?1, 'long', 'limit', 1, 4000, 3900, 0, 'pending', 1), (2, 'user:1', ?1, 'long', 'limit', 1, 4000, 3900, 0, 'filled', 1)`, level.Gold)
	position := func(id int, exit int64, price float64) {
		run(`INSERT INTO demo_positions (id, owner, symbol, side, lots, entry, entry_ts, stop, target, exit, exit_ts, pnl, mae, mfe, closed_lots, closed_sum, first_stop)
			VALUES (?, 'user:1', ?, 'long', 1, 4000, ?, 3900, 4200, ?, ?, 100, 3950, 4100, 0.5, 2050, 3900)`, id, level.Gold, thursday.UnixMilli(), price, exit)
		run(`INSERT INTO journal_trades (id, owner, symbol, side, entry_ts, entry_price, stop_price, target_price, exit_price, exit_ts, source, pnl, created)
			VALUES (?, 'user:1', ?, 'long', ?, 4000, 3900, 4200, ?, ?, 'demo', 100, 1)`, id, level.Gold, thursday.UnixMilli(), price, exit)
	}
	position(1, 0, 0)
	position(2, monday.UnixMilli(), 4100)
	run(`INSERT INTO journal_trades (id, owner, symbol, side, entry_ts, entry_price, stop_price, source, created) VALUES (3, 'user:1', ?, 'long', ?, 4000, 3900, '', 1)`,
		level.Gold, thursday.UnixMilli())
	run(`INSERT INTO user_prefs (owner, key, value, updated) VALUES ('g', 'guest.built', '{}', 1), ('g', 'look', '{}', 1)`)

	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := goldAtSpot(tx, levels, monday); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	pricesOf := func(q string, args ...any) (out []float64) {
		t.Helper()
		var data string
		if err := s.db.QueryRow(q, args...).Scan(&data); err != nil {
			t.Fatal(err)
		}
		var inner string
		if json.Unmarshal([]byte(data), &inner) == nil {
			data = strings.TrimSuffix(strings.TrimPrefix(inner, "["), "]")
		}
		var o struct {
			Points []struct{ Price float64 }
			Locked bool
			Z      int
			Style  map[string]any
		}
		if err := json.Unmarshal([]byte(data), &o); err != nil || !o.Locked || o.Z != 3 || o.Style["color"] != "#4c8dff" {
			t.Errorf("çizimin gerisi değişti: %v %s", err, data)
		}
		for _, p := range o.Points {
			out = append(out, p.Price)
		}
		return out
	}
	if got := pricesOf(`SELECT data FROM drawings WHERE id='line'`); got[0] != 3960 || got[1] != 3920 {
		t.Errorf("çizim %v, her nokta kendi gününün çarpanıyla taşınmalıydı", got)
	}
	if got := pricesOf(`SELECT data FROM drawings WHERE id='plain'`); got[0] != 3920 {
		t.Errorf("sunucunun çizdiği %v", got)
	}
	if got := pricesOf(`SELECT data FROM drawings WHERE id='btc'`); got[0] != 4000 {
		t.Errorf("başka sembolün çizimi %v", got)
	}
	if got := pricesOf(`SELECT drawings FROM snapshots WHERE id=1`); got[0] != 3960 {
		t.Errorf("kayıtlı grafiğin çizimi %v", got)
	}

	row := func(q string, want ...float64) {
		t.Helper()
		got := make([]float64, len(want))
		into := make([]any, len(want))
		for i := range got {
			into[i] = &got[i]
		}
		if err := s.db.QueryRow(q).Scan(into...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		for i := range want {
			if math.Abs(got[i]-want[i]) > 1e-6 {
				t.Errorf("%s: %v, %v bekleniyordu", q, got, want)
				return
			}
		}
	}
	row(`SELECT price FROM alerts WHERE id=1`, 3920)
	row(`SELECT price FROM alerts WHERE id=2`, 3960)
	row(`SELECT price FROM alerts WHERE id=4`, 0)
	row(`SELECT price FROM alerts WHERE id=5`, 4000)
	var geom string
	s.db.QueryRow(`SELECT geom FROM alerts WHERE id=3`).Scan(&geom)
	if want := geomOf([]AlertPoint{{Time: thursday.Unix(), Price: 3960}, {Time: monday.Unix(), Price: 3920}}); geom != want {
		t.Errorf("eğik alarm %s, %s bekleniyordu", geom, want)
	}
	row(`SELECT price, stop, target FROM demo_orders WHERE id=1`, 3920, 3822, 0)
	row(`SELECT price FROM demo_orders WHERE id=2`, 4000)
	// Open: held to today's price. Closed: on its candles, stop and exit alike.
	row(`SELECT entry, stop, target, exit, mae, mfe, first_stop, closed_sum, pnl FROM demo_positions WHERE id=1`, 3920, 3822, 4116, 0, 3871, 4018, 3822, 2009, 100)
	row(`SELECT entry, stop, target, exit, pnl FROM demo_positions WHERE id=2`, 3960, 3861, 4158, 4059, 100)
	row(`SELECT entry_price, stop_price, target_price, pnl FROM journal_trades WHERE id=1`, 3920, 3822, 4116, 100)
	row(`SELECT entry_price, stop_price, exit_price FROM journal_trades WHERE id=2`, 3960, 3861, 4059)
	row(`SELECT entry_price, stop_price FROM journal_trades WHERE id=3`, 4000, 3900) // typed by hand: the broker's
	row(`SELECT COUNT(*) FROM user_prefs`, 1)
}

func TestLevelsAreKeptOnce(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	day := time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC)
	for _, k := range []float64{0.9985, 0.9} { // a day's prices have been shown at the first
		if err := s.SaveLevel(level.Gold, day, k, 4); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Levels(level.Gold)
	if err != nil || len(got) != 1 || got[day] != 0.9985 {
		t.Errorf("%v %v", got, err)
	}
}
