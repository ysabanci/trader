package server

import (
	"errors"
	"log"
	"net/http"
	"time"

	"trader/internal/notify"
	"trader/internal/store"
)

// telegramPref is where the Telegram routes are kept. They are filed under no
// account: the bot, the administrator's chat and the group are the service's,
// so which messages go where is the service's setting too.
const telegramPref = "telegram"

// SetTelegram attaches the Telegram notifier and has it read its routes from
// the store on every message. Nil means Telegram is not set up.
func (s *Server) SetTelegram(tg *notify.Telegram) {
	s.tg = tg
	tg.SetRoutes(s.telegramRoutes)
	s.bot = s.newBot()
}

// telegramRoutes is the saved setting, or the defaults while none is saved.
func (s *Server) telegramRoutes() notify.Routes {
	var r notify.Routes
	if err := s.store.Pref("", telegramPref, &r); err != nil {
		if !errors.Is(err, store.ErrNoPref) {
			log.Printf("telegram: ayar okunamadı, varsayılan kullanılıyor: %v", err)
		}
		return notify.DefaultRoutes()
	}
	n, err := r.Normalize()
	if err != nil {
		log.Printf("telegram: kayıtlı ayar geçersiz, varsayılan kullanılıyor: %v", err)
		return notify.DefaultRoutes()
	}
	return n
}

func (s *Server) routeTelegram(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/telegram", s.telegramGet)
	mux.HandleFunc("PUT /api/telegram", s.telegramPut)
}

func (s *Server) telegramState() map[string]any {
	return map[string]any{
		"private": s.tg != nil,
		"group":   s.tg.HasGroup(),
		"kinds":   notify.Kinds,
		"routes":  s.telegramRoutes(),
	}
}

func (s *Server) telegramGet(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if requireAdmin(w, r) == nil {
		return
	}
	writeJSON(w, http.StatusOK, s.telegramState())
}

func (s *Server) telegramPut(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	var req struct {
		Routes notify.Routes `json:"routes"`
	}
	if err := decode(w, r, &req, 1<<12); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	routes, err := req.Routes.Normalize()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetPref("", telegramPref, routes, time.Now()); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.telegramState())
}
