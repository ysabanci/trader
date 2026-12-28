package store

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"trader/internal/level"
)

// levelsSchema keeps the days' factors worked out since the release (level.Keeper).
// day is when it opened, in Unix seconds.
const levelsSchema = `
CREATE TABLE IF NOT EXISTS levels (
  symbol  TEXT NOT NULL,
  day     INTEGER NOT NULL,
  factor  REAL NOT NULL,
  indices INTEGER NOT NULL DEFAULT 0,
  created INTEGER NOT NULL,
  PRIMARY KEY (symbol, day)
);
`

// Levels returns symbol's days and their factors.
func (s *Store) Levels(symbol string) (map[time.Time]float64, error) {
	rows, err := s.db.Query(`SELECT day, factor FROM levels WHERE symbol = ?`, symbol)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[time.Time]float64{}
	for rows.Next() {
		var day int64
		var k float64
		if err := rows.Scan(&day, &k); err != nil {
			return nil, err
		}
		out[time.Unix(day, 0).UTC()] = k
	}
	return out, rows.Err()
}

// SaveLevel keeps a day's factor and how many indices it was read from. One that is
// there stays: its prices have been shown at it.
func (s *Store) SaveLevel(symbol string, start time.Time, k float64, indices int) error {
	_, err := s.db.Exec(`INSERT INTO levels (symbol, day, factor, indices, created) VALUES (?,?,?,?,?)
		ON CONFLICT (symbol, day) DO NOTHING`, symbol, start.Unix(), k, indices, time.Now().UTC().UnixMilli())
	return err
}

// goldAtSpot moves with gold's chart what was put on it, when the chart moved to
// spot (package level): a drawing's points and a sloped alert's by their own day's
// factor, as the candles under them, and what waits for a price or stands open in a
// demo by today's, as the price it is held to. A demo's closed trades move by the
// day they were opened on, stop, target and exit alike, so that they lie on their
// candles and make the same R; their money stays what it was. Trades typed into the
// Journal are the broker's prices, and are not touched.
func goldAtSpot(tx *sql.Tx, levels *level.Levels, now time.Time) error {
	at := func(t time.Time) float64 { return levels.At(level.Gold, t) }
	today := at(now)

	// The drawings, and what each moved by, for the alerts that hang on them.
	hung := map[[2]string]float64{}
	type row struct {
		key  [2]string
		data []byte
	}
	read := func(query string) ([]row, error) {
		rows, err := tx.Query(query, level.Gold)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.key[0], &r.key[1], &r.data); err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, rows.Err()
	}
	drawn, err := read(`SELECT owner, id, data FROM drawings WHERE symbol = ?`)
	if err != nil {
		return err
	}
	for _, r := range drawn {
		data, k, err := movePoints(r.data, at)
		if err != nil {
			continue // not an object the chart could draw either
		}
		hung[r.key] = k
		if _, err := tx.Exec(`UPDATE drawings SET data = ? WHERE owner = ? AND id = ?`, string(data), r.key[0], r.key[1]); err != nil {
			return err
		}
	}
	saved, err := read(`SELECT id, owner, drawings FROM snapshots WHERE symbol = ?`)
	if err != nil {
		return err
	}
	for _, r := range saved {
		data, err := inText(r.data, func(list []byte) ([]byte, error) {
			var items []json.RawMessage
			if err := json.Unmarshal(list, &items); err != nil {
				return nil, err
			}
			for i, item := range items {
				if moved, _, err := movePoints(item, at); err == nil {
					items[i] = moved
				}
			}
			return json.Marshal(items)
		})
		if err != nil {
			continue
		}
		if _, err := tx.Exec(`UPDATE snapshots SET drawings = ? WHERE id = ?`, string(data), r.key[0]); err != nil {
			return err
		}
	}

	type alert struct {
		id                   int64
		owner, geom, drawing string
	}
	var alerts []alert
	rows, err := tx.Query(`SELECT id, owner, geom, drawing_id FROM alerts WHERE symbol = ?`, level.Gold)
	if err != nil {
		return err
	}
	for rows.Next() {
		var a alert
		if err := rows.Scan(&a.id, &a.owner, &a.geom, &a.drawing); err != nil {
			rows.Close()
			return err
		}
		alerts = append(alerts, a)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, a := range alerts {
		k, on := hung[[2]string{a.owner, a.drawing}]
		if a.drawing == "" || !on {
			k = today
		}
		if a.geom != "" {
			var points []AlertPoint
			if json.Unmarshal([]byte(a.geom), &points) == nil {
				for i := range points {
					points[i].Price = places(points[i].Price*at(time.Unix(points[i].Time, 0)), 4)
				}
				a.geom = geomOf(points)
			}
		}
		if _, err := tx.Exec(`UPDATE alerts SET price = ROUND(price * ?, 4), geom = ? WHERE id = ?`, k, a.geom, a.id); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`UPDATE demo_orders SET price = ROUND(price * ?1, 2), stop = ROUND(stop * ?1, 2), target = ROUND(target * ?1, 2)
		WHERE symbol = ?2 AND status = 'pending'`, today, level.Gold); err != nil {
		return err
	}
	for _, t := range []struct{ find, move string }{
		{`SELECT id, entry_ts, exit_ts FROM demo_positions WHERE symbol = ?`,
			`UPDATE demo_positions SET entry = ROUND(entry * ?1, 2), stop = ROUND(stop * ?1, 2), target = ROUND(target * ?1, 2), exit = ROUND(exit * ?1, 2),
			 mae = ROUND(mae * ?1, 2), mfe = ROUND(mfe * ?1, 2), first_stop = ROUND(first_stop * ?1, 2), closed_sum = closed_sum * ?1 WHERE id = ?2`},
		{`SELECT id, entry_ts, exit_ts FROM journal_trades WHERE symbol = ? AND source = 'demo'`,
			`UPDATE journal_trades SET entry_price = ROUND(entry_price * ?1, 2), stop_price = ROUND(stop_price * ?1, 2), target_price = ROUND(target_price * ?1, 2),
			 exit_price = ROUND(exit_price * ?1, 2), mae_price = ROUND(mae_price * ?1, 2), mfe_price = ROUND(mfe_price * ?1, 2) WHERE id = ?2`},
	} {
		moves := map[int64]float64{}
		rows, err := tx.Query(t.find, level.Gold)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, entry, exit int64
			if err := rows.Scan(&id, &entry, &exit); err != nil {
				rows.Close()
				return err
			}
			moves[id] = today
			if exit != 0 {
				moves[id] = at(time.UnixMilli(entry))
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for id, k := range moves {
			if _, err := tx.Exec(t.move, k, id); err != nil {
				return err
			}
		}
	}
	// The sample account traded on the old candles: it is built again.
	_, err = tx.Exec(`DELETE FROM user_prefs WHERE key = 'guest.built'`)
	return err
}

// inText gives fn what data says and puts its answer back the same way: what the page
// draws is kept as it was sent, JSON inside a JSON string, and what the server draws
// (the sample account's) as plain JSON.
func inText(data []byte, fn func([]byte) ([]byte, error)) ([]byte, error) {
	var text string
	if json.Unmarshal(data, &text) != nil {
		return fn(data)
	}
	out, err := fn([]byte(text))
	if err != nil {
		return nil, err
	}
	return json.Marshal(string(out))
}

// movePoints multiplies the prices of an object's points by their own days' factors,
// leaving everything else it says as it was; the factor is its first point's.
func movePoints(data []byte, at func(time.Time) float64) ([]byte, float64, error) {
	first := 1.0
	out, err := inText(data, func(object []byte) (moved []byte, err error) {
		moved, first, err = moveObject(object, at)
		return moved, err
	})
	return out, first, err
}

func moveObject(data []byte, at func(time.Time) float64) ([]byte, float64, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		return nil, 0, err
	}
	var points []map[string]any
	dec := json.NewDecoder(bytes.NewReader(object["points"]))
	dec.UseNumber() // a time is written back as it was
	if err := dec.Decode(&points); err != nil {
		return nil, 0, err
	}
	first := 1.0
	for i, p := range points {
		t, terr := number(p["time"])
		price, perr := number(p["price"])
		if terr != nil || perr != nil {
			return nil, 0, fmt.Errorf("nokta %d okunamadı", i)
		}
		k := at(time.Unix(int64(t), 0))
		if i == 0 {
			first = k
		}
		p["price"] = places(price*k, 4)
	}
	moved, err := json.Marshal(points)
	if err != nil {
		return nil, 0, err
	}
	object["points"] = moved
	out, err := json.Marshal(object)
	return out, first, err
}

func number(v any) (float64, error) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, fmt.Errorf("sayı değil: %v", v)
	}
	return n.Float64()
}

func places(v float64, n int) float64 {
	p := math.Pow10(n)
	return math.Round(v*p) / p
}
