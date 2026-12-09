package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trader/internal/alerts"
	"trader/internal/levels"
	"trader/internal/live"
	"trader/internal/market"
	"trader/internal/notify"
	"trader/internal/store"
)

// SetAlerts attaches the alert engine. Without one the endpoints still store
// alerts; nothing watches them.
func (s *Server) SetAlerts(e *alerts.Engine) { s.alerts = e }

// SweepLevels is the detector's reading of a symbol right now, for sweep alerts.
func (s *Server) SweepLevels(ctx context.Context, symbol string) ([]levels.Level, error) {
	return s.detect(ctx, symbol)
}

// AlertBars reads a symbol's candles for the alert engine: the ones its chart
// shows, through the same cache.
func (s *Server) AlertBars(ctx context.Context, symbol string, iv market.Interval, from, to time.Time) ([]market.Candle, error) {
	canon, err := s.feed.Canonical(symbol)
	if err != nil {
		return nil, err
	}
	return s.feed.Candles(ctx, canon, iv, from, to)
}

func (s *Server) routeAlerts(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/alerts", s.alertList)
	mux.HandleFunc("POST /api/alerts", s.alertCreate)
	mux.HandleFunc("PATCH /api/alerts", s.alertUpdate)
	mux.HandleFunc("DELETE /api/alerts", s.alertDelete)
	mux.HandleFunc("POST /api/alerts/test", s.alertTest)
	mux.HandleFunc("GET /api/alerts/levels", s.alertLevels)
}

// alertLevels lists the levels a level alert can follow on a symbol, as they
// stand now, for the pane to show beside each switch.
func (s *Server) alertLevels(w http.ResponseWriter, r *http.Request) {
	sym := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if sym == "" {
		writeErr(w, http.StatusBadRequest, say("sembol gerekli"))
		return
	}
	ls, err := s.detect(r.Context(), sym)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	out := make([]levels.Level, 0, len(ls))
	for _, l := range ls {
		if _, ok := store.LevelKeys[string(l.Kind)]; ok {
			out = append(out, l)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"levels": out})
}

// alertsChanged makes a change take effect: the engine re-reads what to
// watch and the collectors stream any symbol only an alert needs.
func (s *Server) alertsChanged() {
	s.alerts.Reload()
	s.resubscribe()
}

func (s *Server) alertList(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.Alerts(owner(r), strings.TrimSpace(r.URL.Query().Get("symbol")))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"alerts":   items,
		"telegram": s.TelegramReaches(owner(r)),
		"link":     s.telegramLinkState(r),
		"push":     s.pushInfo(owner(r)),
	})
}

func (s *Server) alertCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Symbol    string     `json:"symbol"`
		Kind      string     `json:"kind"`
		Price     float64    `json:"price"`
		Cond      string     `json:"cond"`
		DrawingID string     `json:"drawingId"`
		Space     string     `json:"space"`
		Mode      string     `json:"mode"`
		Close     string     `json:"close"`
		Level     string     `json:"level"`
		Expires   *time.Time `json:"expires"`
		Note      string     `json:"note"`
	}
	if err := decode(w, r, &req, 1<<14); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	a := store.Alert{
		Owner: owner(r), Symbol: req.Symbol, Kind: req.Kind, Price: req.Price, Cond: req.Cond,
		Mode: req.Mode, Close: req.Close, Level: req.Level, Expires: req.Expires, Note: req.Note,
	}
	// An alert on a drawing takes its geometry from the stored drawing, not
	// from the request: the two can then never disagree, and the drawing's
	// next save keeps it in step.
	if req.DrawingID != "" {
		d, err := s.store.DrawingByID(owner(r), strings.TrimSpace(req.Space), req.DrawingID)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		kind, price, pts, ok := alerts.FromDrawing(d.Tool, d.Data)
		if !ok {
			writeErr(w, http.StatusBadRequest, errors.New("bu çizime alarm kurulamaz"))
			return
		}
		a.Symbol, a.Kind, a.Price, a.Points = d.Symbol, kind, price, pts
		a.DrawingID, a.Tool = d.ID, d.Tool
	}
	if a.Expires != nil && !a.Expires.After(time.Now()) {
		writeErr(w, http.StatusBadRequest, errors.New("bitiş zamanı geçmişte"))
		return
	}
	id, err := s.store.AddAlert(a)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.alertsChanged()
	created, err := s.store.Alert(owner(r), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, created)
}

func alertID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("geçerli bir alarm id gerekli")
	}
	return id, nil
}

func (s *Server) alertUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := alertID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var p store.AlertPatch
	if err := decode(w, r, &p, 1<<14); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	a, err := s.store.UpdateAlert(owner(r), id, p)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.alertsChanged()
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) alertDelete(w http.ResponseWriter, r *http.Request) {
	id, err := alertID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.DeleteAlert(owner(r), id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	s.alertsChanged()
	w.WriteHeader(http.StatusNoContent)
}

// alertTest proves every delivery path works before an alert depends on
// them: a message on this page, one in Telegram, and one on each browser with
// notifications on. The administrator's Telegram message goes to every chat
// of the service whatever the routes say, so a chat no message is routed to
// yet can be checked too; anyone else's to the chat they linked.
func (s *Server) alertTest(w http.ResponseWriter, r *http.Request) {
	text := "🔔 trader bağlandı — seçtiğin bildirimler buraya gelecek."
	telegram, group := false, false
	if a := authedOf(r); s.tg != nil && a != nil && a.user.IsAdmin() {
		group = s.tg.Broadcast(text)
		telegram = true
	} else {
		telegram = s.tellTelegram(owner(r), notify.KindAlert, text)
	}
	pushed := s.pushTell(owner(r), notify.KindAlert, text)
	if s.hub != nil {
		s.hub.Publish(live.Event{Type: "alert", Owner: owner(r), Data: map[string]any{
			"test": true, "text": text, "at": time.Now().UTC(),
		}})
	}
	writeJSON(w, http.StatusOK, map[string]any{"telegram": telegram, "group": group, "push": pushed})
}

// syncDrawingAlerts keeps a drawing's alerts on the drawing after it is saved.
func (s *Server) syncDrawingAlerts(ownerKey string, d store.Drawing) {
	kind, price, pts, ok := alerts.FromDrawing(d.Tool, d.Data)
	if !ok {
		return
	}
	if n, err := s.store.SyncDrawingAlerts(ownerKey, d.ID, kind, price, pts); err == nil && n > 0 {
		s.alerts.Reload()
	}
}
