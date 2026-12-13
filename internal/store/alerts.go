package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// alertsSchema holds price alerts. An alert is either free-standing (a price)
// or tied to a drawing, in which case its geometry is a copy of the drawing's
// that the server refreshes whenever the drawing is saved: the engine reads one
// table and never has to understand drawing data itself.
const alertsSchema = `
CREATE TABLE IF NOT EXISTS alerts (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  owner      TEXT NOT NULL,
  symbol     TEXT NOT NULL,
  kind       TEXT NOT NULL,
  cond       TEXT NOT NULL DEFAULT '',
  price      REAL NOT NULL DEFAULT 0,
  geom       TEXT NOT NULL DEFAULT '',
  drawing_id TEXT NOT NULL DEFAULT '',
  tool       TEXT NOT NULL DEFAULT '',
  mode       TEXT NOT NULL DEFAULT 'once',
  expires    INTEGER NOT NULL DEFAULT 0,
  note       TEXT NOT NULL DEFAULT '',
  active     INTEGER NOT NULL DEFAULT 1,
  fired      INTEGER NOT NULL DEFAULT 0,
  triggered  INTEGER NOT NULL DEFAULT 0,
  created    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS alerts_owner_symbol ON alerts (owner, symbol);
CREATE INDEX IF NOT EXISTS alerts_active ON alerts (active);
`

// Alert kinds and the conditions each takes.
const (
	AlertPrice = "price" // a level: cond up, down or cross
	AlertLine  = "line"  // a sloped line through two points, extended right: up, down, cross
	AlertZone  = "zone"  // a price band: cond enter or exit
	AlertSweep = "sweep" // ChartGo reports a level swept on the symbol
	// AlertLevel follows one of the detector's levels (Level) as it rolls to
	// the new day's or week's: cond cross, or sweep for traded through and
	// closed back.
	AlertLevel = "level"

	CondUp    = "up"
	CondDown  = "down"
	CondCross = "cross"
	CondEnter = "enter"
	CondExit  = "exit"
	CondSweep = "sweep"

	ModeOnce  = "once"
	ModeEvery = "every"
)

// MaxAlertsPerOwner bounds what one account can make the engine watch.
const MaxAlertsPerOwner = 200

// AlertPoint is a chart anchor: epoch seconds and a price.
type AlertPoint struct {
	Time  int64   `json:"time"`
	Price float64 `json:"price"`
}

// Alert is one armed (or spent) condition.
type Alert struct {
	ID        int64        `json:"id"`
	Owner     string       `json:"-"`
	Symbol    string       `json:"symbol"`
	Kind      string       `json:"kind"`
	Cond      string       `json:"cond"`
	Price     float64      `json:"price,omitempty"`
	Points    []AlertPoint `json:"points,omitempty"`
	DrawingID string       `json:"drawingId,omitempty"`
	Tool      string       `json:"tool,omitempty"`
	Mode      string       `json:"mode"`
	Close     string       `json:"close,omitempty"` // a timeframe: fire on its candle's close, not on a touch
	Level     string       `json:"level,omitempty"` // a level alert's level: one of LevelKeys
	Expires   *time.Time   `json:"expires,omitempty"`
	Note      string       `json:"note"`
	Active    bool         `json:"active"`
	Fired     int          `json:"fired"`
	Triggered *time.Time   `json:"triggered,omitempty"`
	Created   time.Time    `json:"created"`
}

// Validate checks that an alert describes something the engine can watch.
func (a *Alert) Validate() error {
	a.Symbol = strings.TrimSpace(a.Symbol)
	a.Note = strings.TrimSpace(a.Note)
	if a.Symbol == "" || len(a.Symbol) > 64 {
		return errors.New("alarm için sembol gerekli")
	}
	if len([]rune(a.Note)) > 200 {
		return errors.New("not en fazla 200 karakter")
	}
	if a.Mode == "" {
		a.Mode = ModeOnce
	}
	if a.Mode != ModeOnce && a.Mode != ModeEvery {
		return fmt.Errorf("bilinmeyen alarm sıklığı %q", a.Mode)
	}
	if a.Close != "" && !CloseFrames[a.Close] {
		return fmt.Errorf("mum kapanışı için bilinmeyen periyot %q", a.Close)
	}
	switch a.Kind {
	case AlertPrice:
		if !(a.Price > 0) {
			return errors.New("alarm fiyatı sıfırdan büyük olmalı")
		}
		if a.Cond != CondUp && a.Cond != CondDown && a.Cond != CondCross {
			return fmt.Errorf("fiyat alarmı için koşul up/down/cross olmalı, %q geldi", a.Cond)
		}
	case AlertLine:
		if len(a.Points) != 2 || a.Points[0].Time == a.Points[1].Time {
			return errors.New("çizgi alarmı iki ayrı zamanda iki nokta ister")
		}
		if a.Cond != CondUp && a.Cond != CondDown && a.Cond != CondCross {
			return fmt.Errorf("çizgi alarmı için koşul up/down/cross olmalı, %q geldi", a.Cond)
		}
	case AlertZone:
		if len(a.Points) != 2 || a.Points[0].Price == a.Points[1].Price {
			return errors.New("bölge alarmı iki farklı fiyat ister")
		}
		// Entering is what a zone alert meant before leaving could be
		// chosen; any other condition still reads as that.
		if a.Cond != CondExit {
			a.Cond = CondEnter
		}
	case AlertSweep:
		a.Cond, a.Price, a.Points, a.Close = "", 0, nil, ""
	case AlertLevel:
		sweepable, ok := LevelKeys[a.Level]
		if !ok {
			return fmt.Errorf("bilinmeyen seviye %q", a.Level)
		}
		if a.Cond == "" {
			a.Cond = CondCross
		}
		if a.Cond != CondCross && a.Cond != CondSweep {
			return fmt.Errorf("seviye alarmı için koşul cross/sweep olmalı, %q geldi", a.Cond)
		}
		if a.Cond == CondSweep && !sweepable {
			return errors.New("bu seviye süpürülmez; dokununca seçilebilir")
		}
		a.Price, a.Points, a.Close = 0, nil, ""
	default:
		return fmt.Errorf("bilinmeyen alarm türü %q", a.Kind)
	}
	for _, p := range a.Points {
		if !(p.Price > 0) {
			return errors.New("alarm noktalarının fiyatı sıfırdan büyük olmalı")
		}
	}
	return nil
}

// LevelKeys are the levels a level alert can follow (internal/levels kinds),
// each with whether it can be swept: a day's open is a reference, not a pool
// of orders.
var LevelKeys = map[string]bool{
	"pdh": true, "pdl": true, "pwh": true, "pwl": true,
	"asia_high": true, "asia_low": true, "london_high": true, "london_low": true,
	"dopen": false,
}

// CloseFrames are the timeframes an alert can wait for a candle close on.
var CloseFrames = map[string]bool{"1m": true, "5m": true, "15m": true, "30m": true, "1h": true, "4h": true, "1d": true}

const alertCols = `id, owner, symbol, kind, cond, price, geom, drawing_id, tool, mode, close_tf, level_key, expires, note, active, fired, triggered, created`

func scanAlert(row interface{ Scan(...any) error }) (Alert, error) {
	var a Alert
	var geom string
	var expires, triggered, created int64
	var active int
	if err := row.Scan(&a.ID, &a.Owner, &a.Symbol, &a.Kind, &a.Cond, &a.Price, &geom, &a.DrawingID,
		&a.Tool, &a.Mode, &a.Close, &a.Level, &expires, &a.Note, &active, &a.Fired, &triggered, &created); err != nil {
		return a, err
	}
	if geom != "" {
		_ = json.Unmarshal([]byte(geom), &a.Points)
	}
	a.Active = active == 1
	if expires > 0 {
		t := time.UnixMilli(expires).UTC()
		a.Expires = &t
	}
	if triggered > 0 {
		t := time.UnixMilli(triggered).UTC()
		a.Triggered = &t
	}
	a.Created = time.UnixMilli(created).UTC()
	return a, nil
}

func geomOf(points []AlertPoint) string {
	if len(points) == 0 {
		return ""
	}
	b, _ := json.Marshal(points)
	return string(b)
}

func msOrZero(t *time.Time) int64 {
	if t == nil || t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// AddAlert stores a new alert and returns its id.
func (s *Store) AddAlert(a Alert) (int64, error) {
	if err := a.Validate(); err != nil {
		return 0, err
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM alerts WHERE owner=?`, a.Owner).Scan(&n); err != nil {
		return 0, err
	}
	if n >= MaxAlertsPerOwner {
		return 0, fmt.Errorf("en fazla %d alarm kurulabilir; eskilerden silin", MaxAlertsPerOwner)
	}
	res, err := s.db.Exec(`INSERT INTO alerts (owner, symbol, kind, cond, price, geom, drawing_id, tool, mode, close_tf, level_key, expires, note, active, created)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,1,?)`,
		a.Owner, a.Symbol, a.Kind, a.Cond, a.Price, geomOf(a.Points), a.DrawingID, a.Tool, a.Mode, a.Close, a.Level,
		msOrZero(a.Expires), a.Note, time.Now().UTC().UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Alert returns one of an owner's alerts.
func (s *Store) Alert(owner string, id int64) (Alert, error) {
	a, err := scanAlert(s.db.QueryRow(`SELECT `+alertCols+` FROM alerts WHERE owner=? AND id=?`, owner, id))
	if errors.Is(err, sql.ErrNoRows) {
		return a, errors.New("alarm bulunamadı")
	}
	return a, err
}

// Alerts lists an owner's alerts, newest first; an empty symbol lists all.
func (s *Store) Alerts(owner, symbol string) ([]Alert, error) {
	rows, err := s.db.Query(`SELECT `+alertCols+` FROM alerts
		WHERE owner=? AND (?='' OR symbol=?) ORDER BY active DESC, id DESC`, owner, symbol, symbol)
	if err != nil {
		return nil, err
	}
	return collectAlerts(rows)
}

// ActiveAlerts is every armed alert of every account: what the engine watches.
func (s *Store) ActiveAlerts() ([]Alert, error) {
	rows, err := s.db.Query(`SELECT ` + alertCols + ` FROM alerts WHERE active=1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return collectAlerts(rows)
}

// AlertStats is how many alerts of every account are armed and when any
// alert last fired (zero: none ever has; an alert that never fired keeps 0
// there, not NULL), for the Sistem page.
func (s *Store) AlertStats() (armed int, lastFired time.Time, err error) {
	var last sql.NullInt64
	err = s.db.QueryRow(`SELECT COALESCE(SUM(active), 0), MAX(NULLIF(triggered, 0)) FROM alerts`).Scan(&armed, &last)
	if last.Valid {
		lastFired = time.UnixMilli(last.Int64).UTC()
	}
	return armed, lastFired, err
}

func collectAlerts(rows *sql.Rows) ([]Alert, error) {
	defer rows.Close()
	out := []Alert{}
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AlertSymbols lists the symbols armed alerts watch, so they are streamed
// even when no watchlist or open chart holds them.
func (s *Store) AlertSymbols() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT symbol FROM alerts WHERE active=1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var sym string
		if err := rows.Scan(&sym); err != nil {
			return nil, err
		}
		out = append(out, sym)
	}
	return out, rows.Err()
}

// AlertPatch is what an owner may change on an existing alert. Nil leaves a
// field alone.
type AlertPatch struct {
	Active *bool `json:"active"`
	// Price moves a price alert's level: its line dragged on the chart. An
	// alert on a drawing moves with the drawing instead.
	Price   *float64   `json:"price"`
	Cond    *string    `json:"cond"`
	Mode    *string    `json:"mode"`
	Close   *string    `json:"close"`
	Note    *string    `json:"note"`
	Expires *time.Time `json:"expires"`
	// NoExpiry clears the expiry; a nil Expires cannot say that by itself.
	NoExpiry bool `json:"noExpiry"`
}

// UpdateAlert applies a patch, re-validating the result. Re-arming an alert
// that already fired starts it afresh.
func (s *Store) UpdateAlert(owner string, id int64, p AlertPatch) (Alert, error) {
	a, err := s.Alert(owner, id)
	if err != nil {
		return a, err
	}
	rearm := false
	if p.Active != nil {
		rearm = *p.Active && !a.Active
		a.Active = *p.Active
	}
	if p.Price != nil {
		if a.Kind != AlertPrice || a.DrawingID != "" {
			return a, errors.New("bu alarmın fiyatı çizimiyle birlikte değişir")
		}
		a.Price = *p.Price
	}
	if p.Cond != nil {
		a.Cond = *p.Cond
	}
	if p.Mode != nil {
		a.Mode = *p.Mode
	}
	if p.Close != nil {
		a.Close = *p.Close
	}
	if p.Note != nil {
		a.Note = *p.Note
	}
	if p.Expires != nil {
		a.Expires = p.Expires
	}
	if p.NoExpiry {
		a.Expires = nil
	}
	if err := a.Validate(); err != nil {
		return a, err
	}
	active := 0
	if a.Active {
		active = 1
	}
	q := `UPDATE alerts SET price=?, cond=?, mode=?, close_tf=?, note=?, expires=?, active=? WHERE owner=? AND id=?`
	args := []any{a.Price, a.Cond, a.Mode, a.Close, a.Note, msOrZero(a.Expires), active, owner, id}
	if rearm {
		q = `UPDATE alerts SET price=?, cond=?, mode=?, close_tf=?, note=?, expires=?, active=?, fired=0, triggered=0 WHERE owner=? AND id=?`
		a.Fired, a.Triggered = 0, nil
	}
	if _, err := s.db.Exec(q, args...); err != nil {
		return a, err
	}
	return a, nil
}

// DeleteAlert removes one alert.
func (s *Store) DeleteAlert(owner string, id int64) error {
	res, err := s.db.Exec(`DELETE FROM alerts WHERE owner=? AND id=?`, owner, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("alarm bulunamadı")
	}
	return nil
}

// MarkAlertFired records a trigger. A once-alert is disarmed in the same
// write, so a restart cannot fire it a second time.
func (s *Store) MarkAlertFired(id int64, at time.Time, disarm bool) error {
	q := `UPDATE alerts SET fired=fired+1, triggered=? WHERE id=?`
	if disarm {
		q = `UPDATE alerts SET fired=fired+1, triggered=?, active=0 WHERE id=?`
	}
	_, err := s.db.Exec(q, at.UTC().UnixMilli(), id)
	return err
}

// DisarmAlert switches an alert off without counting a trigger (it expired).
func (s *Store) DisarmAlert(id int64) error {
	_, err := s.db.Exec(`UPDATE alerts SET active=0 WHERE id=?`, id)
	return err
}

// SyncDrawingAlerts gives the alerts tied to a drawing its current geometry.
// Called on every save of the drawing, so dragging a line moves its alert.
// It reports how many alerts were updated.
func (s *Store) SyncDrawingAlerts(owner, drawingID, kind string, price float64, points []AlertPoint) (int64, error) {
	if drawingID == "" {
		return 0, nil
	}
	res, err := s.db.Exec(`UPDATE alerts SET kind=?, price=?, geom=? WHERE owner=? AND drawing_id=?`,
		kind, price, geomOf(points), owner, drawingID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DeleteDrawingAlerts removes the alerts tied to a drawing that was deleted.
func (s *Store) DeleteDrawingAlerts(owner, drawingID string) (int64, error) {
	if drawingID == "" {
		return 0, nil
	}
	res, err := s.db.Exec(`DELETE FROM alerts WHERE owner=? AND drawing_id=?`, owner, drawingID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// DrawingByID returns one of an owner's drawings in a space.
func (s *Store) DrawingByID(owner, space, id string) (Drawing, error) {
	var d Drawing
	var raw string
	var ms int64
	err := s.db.QueryRow(`SELECT id, symbol, interval, tool, data, updated FROM drawings
		WHERE owner=? AND space=? AND id=?`, owner, space, id).
		Scan(&d.ID, &d.Symbol, &d.Interval, &d.Tool, &raw, &ms)
	if errors.Is(err, sql.ErrNoRows) {
		return d, errors.New("çizim bulunamadı")
	}
	if err != nil {
		return d, err
	}
	d.Data = json.RawMessage(raw)
	d.Updated = time.UnixMilli(ms).UTC()
	return d, nil
}

// DeleteOrphanAlerts removes an owner's drawing alerts whose drawing no longer
// exists — what clearing a whole chart leaves behind.
func (s *Store) DeleteOrphanAlerts(owner string) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM alerts WHERE owner=? AND drawing_id<>''
		AND drawing_id NOT IN (SELECT id FROM drawings WHERE owner=?)`, owner, owner)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
