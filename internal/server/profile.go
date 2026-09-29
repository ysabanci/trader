package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trader/internal/auth"
	"trader/internal/store"
)

// The profile page: a signed-in user changes their own username and name,
// their password, and ends sessions on other devices. The e-mail address is
// not editable here — it is both the sign-in name and where reset links go, so
// changing it needs the new address confirmed first, which this page does not
// do.

func (s *Server) routeProfile(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/profile", s.updateProfile)
	mux.HandleFunc("POST /api/auth/password", s.changePassword)
	mux.HandleFunc("POST /api/auth/logout-others", s.logoutOthers)
}

// profileEdits bounds how often one account can change its profile. A
// username freed by one change can be taken by anyone; cycling through names
// quickly is not something a person needs to do.
var profileEdits = auth.NewWindow(10, time.Hour)

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	a := authedOf(r)
	if a == nil {
		writeErr(w, http.StatusUnauthorized, errors.New("oturum gerekli"))
		return
	}
	var req struct {
		Username  string `json:"username"`
		FirstName string `json:"firstName"`
		LastName  string `json:"lastName"`
	}
	if err := decode(w, r, &req, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz istek"))
		return
	}
	bad := func(field string, err error) {
		writeJSON(w, http.StatusBadRequest, fieldError{Error: err.Error(), Field: field})
	}
	if err := auth.CheckUsername(req.Username); err != nil {
		bad("username", err)
		return
	}
	first, err := auth.CleanName(req.FirstName, "Ad")
	if err != nil {
		bad("firstName", err)
		return
	}
	last, err := auth.CleanName(req.LastName, "Soyad")
	if err != nil {
		bad("lastName", err)
		return
	}
	if !profileEdits.Allow("u:"+strconv.FormatInt(a.user.ID, 10), time.Now()) {
		tooMany(w)
		return
	}
	username := store.NormalizeUsername(req.Username)
	if username != a.user.Username {
		if taken, err := s.store.UsernameTaken(username); err != nil {
			writeErr(w, http.StatusInternalServerError, errors.New("profil kaydedilemedi"))
			return
		} else if taken {
			writeJSON(w, http.StatusConflict, fieldError{Error: "Bu kullanıcı adı alınmış", Field: "username"})
			return
		}
	}
	if err := s.store.SetProfile(a.user.ID, username, first, last); err != nil {
		if errors.Is(err, store.ErrUsernameTaken) {
			writeJSON(w, http.StatusConflict, fieldError{Error: "Bu kullanıcı adı alınmış", Field: "username"})
			return
		}
		writeErr(w, http.StatusInternalServerError, errors.New("profil kaydedilemedi"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"username": username, "firstName": first, "lastName": last})
}

// changePassword needs the current password. A wrong one counts against the
// same throttle as a failed sign-in: otherwise a borrowed session — a laptop
// left open — could be used to guess the password at full speed, and then
// keep the account after the session ends.
//
// Every other session ends; this browser gets a fresh one, so the person
// changing their password stays signed in and anyone else is out.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	a := authedOf(r)
	m := s.sessions
	if a == nil || m == nil {
		writeErr(w, http.StatusUnauthorized, errors.New("oturum gerekli"))
		return
	}
	var req struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &req, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz istek"))
		return
	}
	now := m.now()
	key := "acct:u" + strconv.FormatInt(a.user.ID, 10)
	if wait := m.byAccount.Wait(key, now); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, errors.New("Çok fazla hatalı deneme, biraz sonra tekrar deneyin"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := auth.VerifyPassword(ctx, a.user.PasswordHash, req.Current); err != nil {
		if ctx.Err() != nil {
			writeErr(w, http.StatusServiceUnavailable, errors.New("sunucu meşgul, biraz sonra tekrar deneyin"))
			return
		}
		m.byAccount.Fail(key, now)
		s.store.LogAuthEvent(store.AuthEvent{Time: now, UserID: a.user.ID, Email: a.user.Email, Kind: "password_change_fail",
			IP: clientIP(r), Agent: r.UserAgent()})
		writeJSON(w, http.StatusBadRequest, fieldError{Error: "Mevcut şifre yanlış", Field: "current"})
		return
	}
	if err := auth.CheckPassword(req.Password, a.user.Email); err != nil {
		writeJSON(w, http.StatusBadRequest, fieldError{Error: err.Error(), Field: "password"})
		return
	}
	if req.Password == req.Current {
		writeJSON(w, http.StatusBadRequest, fieldError{Error: "Yeni şifre eskisiyle aynı olamaz", Field: "password"})
		return
	}
	hash, err := auth.HashPassword(ctx, req.Password)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("sunucu meşgul, biraz sonra tekrar deneyin"))
		return
	}
	ended, err := s.store.SetPassword(a.user.ID, hash, now)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("şifre değiştirilemedi"))
		return
	}
	m.byAccount.Reset(key)
	s.store.LogAuthEvent(store.AuthEvent{Time: now, UserID: a.user.ID, Email: a.user.Email, Kind: "password_changed",
		IP: clientIP(r), Agent: r.UserAgent()})
	m.tell("🔑 Trader: şifre değiştirildi, diğer oturumlar kapatıldı\n%s\nIP: %s", a.user.Email, clientIP(r))
	// SetPassword ended this session too; open a new one for this browser.
	if err := s.startSession(w, r, a.user, now); err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New("şifre değişti, yeniden giriş yapın"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ended": max(ended-1, 0)})
}

func (s *Server) logoutOthers(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	a := authedOf(r)
	if a == nil {
		writeErr(w, http.StatusUnauthorized, errors.New("oturum gerekli"))
		return
	}
	n, err := s.store.DeleteOtherSessions(a.user.ID, a.session.Hash)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.store.LogAuthEvent(store.AuthEvent{Time: time.Now(), UserID: a.user.ID, Email: a.user.Email, Kind: "logout_others",
		IP: clientIP(r), Agent: r.UserAgent()})
	writeJSON(w, http.StatusOK, map[string]any{"ended": n})
}

// device describes a session for the list: browser and platform, not the
// raw user agent.
func device(agent string) string {
	if strings.TrimSpace(agent) == "" {
		return "bilinmeyen cihaz"
	}
	return shortAgent(agent)
}
