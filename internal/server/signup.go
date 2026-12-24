package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	netmail "net/mail"
	"strings"
	"time"

	"trader/internal/auth"
	"trader/internal/lang"
	"trader/internal/mail"
	"trader/internal/store"
)

// Sign-up is a request, not an account (see store/registrations.go):
//
//	register → an admin approves in the panel → the activation link is mailed
//	→ the applicant opens it → the account exists and is signed in.
//
// Two e-mails exist and only two: the activation link and the password reset
// link. Nothing is sent on a rejection, and nothing is sent to an address
// that already has an account.
//
// Neither sign-up nor "forgot password" ever says whether an address has an
// account: both answer the same way either way. A username, being public by
// nature, is the one thing sign-up does say is taken.

// Mailer queues e-mail; mail.Queue is the real one.
type Mailer interface {
	Enqueue(mail.Message) error
}

// Link lifetimes.
const (
	activationTTL = 7 * 24 * time.Hour
	resetTTL      = 30 * time.Minute
	// pendingKeep drops requests nobody decided on within a month.
	pendingKeep = 30 * 24 * time.Hour
	// maxPending caps the review list: it is not an unbounded write target for
	// anyone with a script. Past it a request is turned away, and says so.
	maxPending = 200
	// maxPendingPerEmail stops one address from filling the list.
	maxPendingPerEmail = 3
)

type signupLimits struct {
	registerIP  *auth.Window
	activateIP  *auth.Window
	forgotIP    *auth.Window
	forgotEmail *auth.Window
	forgotPause *auth.Window
	forgotDay   *auth.Window // by address, so that nobody's inbox is filled
	forgotAll   *auth.Window // everyone's together, under mail.DailyCap: activations keep the rest
	resetIP     *auth.Window
	fullNote    *auth.Window // the administrator is told once a day that the list is full
}

func newSignupLimits() *signupLimits {
	return &signupLimits{
		registerIP:  auth.NewWindow(5, time.Hour),
		activateIP:  auth.NewWindow(20, time.Hour),
		forgotIP:    auth.NewWindow(10, time.Hour),
		forgotEmail: auth.NewWindow(3, time.Hour),
		forgotPause: auth.NewWindow(1, time.Minute),
		forgotDay:   auth.NewWindow(6, 24*time.Hour),
		forgotAll:   auth.NewWindow(50, 24*time.Hour),
		fullNote:    auth.NewWindow(1, 24*time.Hour),
		resetIP:     auth.NewWindow(20, time.Hour),
	}
}

// SetMail wires outgoing mail. publicURL is where links in mails point.
func (s *Server) SetMail(m Mailer, publicURL string) {
	s.mailer = m
	s.publicURL = strings.TrimRight(publicURL, "/")
}

func (s *Server) routeSignup(mux *http.ServeMux) {
	for _, p := range []string{"register", "forgot", "reset", "activate"} {
		page := p
		mux.HandleFunc("GET /"+page, func(w http.ResponseWriter, r *http.Request) { s.publicPage(w, r, page+".html") })
	}
	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/activate", s.activate)
	mux.HandleFunc("POST /api/auth/forgot", s.forgot)
	mux.HandleFunc("POST /api/auth/reset", s.resetPassword)
	mux.HandleFunc("GET /api/admin/registrations", s.adminRegistrations)
	mux.HandleFunc("POST /api/admin/registrations/{id}/approve", s.adminApprove)
	mux.HandleFunc("POST /api/admin/registrations/{id}/reject", s.adminReject)
}

// publicPage serves a page that needs no session. Someone already signed in
// has no use for sign-up or reset and is sent to the panel.
func (s *Server) publicPage(w http.ResponseWriter, r *http.Request, file string) {
	if authedOf(r) != nil || s.sessions == nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	noStore(w)
	// A reset or activation token sits in the query string; keep it out of
	// the Referer of anything the page loads.
	w.Header().Set("Referrer-Policy", "no-referrer")
	r2 := r.Clone(r.Context())
	r2.URL.Path = "/" + file
	s.assets.ServeHTTP(w, r2)
}

func (s *Server) link(page, token, code string) string {
	to := s.publicURL + page + "?token=" + token
	if code == lang.English {
		to += "&lang=" + code // the page the mail opens speaks as the mail does
	}
	return to
}

func tooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "3600")
	writeErr(w, http.StatusTooManyRequests, errors.New("Çok fazla deneme, lütfen daha sonra tekrar deneyin"))
}

/* ── sign-up ────────────────────────────────────────────────────────────── */

const signupAccepted = "Başvurun alındı. Onaylanınca hesabını açacağın bağlantı e-postana gelecek; spam klasörüne de bak."

func validEmail(e string) bool {
	if len(e) > 254 || !strings.Contains(e, "@") {
		return false
	}
	a, err := netmail.ParseAddress(e)
	return err == nil && a.Address == e
}

type fieldError struct {
	Error string `json:"error"`
	Field string `json:"field"`
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.sessions == nil || s.limits == nil {
		writeErr(w, http.StatusNotFound, errors.New("kayıt kapalı"))
		return
	}
	var req struct {
		Username  string `json:"username"`
		FirstName string `json:"firstName"`
		LastName  string `json:"lastName"`
		Email     string `json:"email"`
		Password  string `json:"password"`
		// Website is a honeypot: the form hides it, people leave it empty,
		// form-filling scripts do not.
		Website string `json:"website"`
	}
	if err := decode(w, r, &req, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz istek"))
		return
	}
	now := time.Now()
	ip := clientIP(r)
	accepted := func() { writeJSON(w, http.StatusAccepted, map[string]any{"message": signupAccepted}) }
	if req.Website != "" {
		accepted()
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
	email := store.NormalizeEmail(req.Email)
	if !validEmail(email) {
		bad("email", errors.New("geçerli bir e-posta adresi girin"))
		return
	}
	if err := auth.CheckPassword(req.Password, email); err != nil {
		bad("password", err)
		return
	}
	if !s.limits.registerIP.Allow("ip:"+clientNet(r), now) {
		tooMany(w)
		return
	}
	if taken, err := s.store.UsernameTaken(req.Username); err != nil {
		writeErr(w, http.StatusInternalServerError, say("başvuru alınamadı"))
		return
	} else if taken {
		writeJSON(w, http.StatusConflict, fieldError{Error: "Bu kullanıcı adı alınmış", Field: "username"})
		return
	}

	// Asked before anything about the address, so that the answer is the same
	// for one that has an account.
	if n, _ := s.store.CountPending(); n >= maxPending {
		log.Printf("signup: bekleyen başvuru sınırı (%d) dolu, yeni başvuru alınmadı", maxPending)
		if s.limits.fullNote.Allow("", now) {
			s.sessions.tell("⚠️ Trader: bekleyen başvuru listesi dolu (%d). Karar verilene kadar yeni başvuru alınmıyor.", maxPending)
		}
		writeErr(w, http.StatusServiceUnavailable, errors.New("Şu an çok fazla başvuru bekliyor. Yarın tekrar dene."))
		return
	}

	// The hash is paid for on every path from here, stored or not, so the
	// time to answer does not tell an existing address from a new one.
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	hash, err := auth.HashPassword(ctx, req.Password)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("sunucu meşgul, biraz sonra tekrar deneyin"))
		return
	}
	if exists, _ := s.store.EmailRegistered(email); exists {
		accepted()
		return
	}
	if n, _ := s.store.PendingForEmail(email); n >= maxPendingPerEmail {
		accepted()
		return
	}
	id, err := s.store.CreateRegistration(store.Registration{Username: req.Username, FirstName: first, LastName: last,
		Email: email, PasswordHash: hash, IP: ip, Agent: r.UserAgent(), Lang: s.langOf(r)}, now)
	if errors.Is(err, store.ErrUsernameTaken) {
		writeJSON(w, http.StatusConflict, fieldError{Error: "Bu kullanıcı adı alınmış", Field: "username"})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, say("başvuru alınamadı"))
		return
	}
	s.store.LogAuthEvent(store.AuthEvent{Time: now, Email: email, Kind: "signup_request", IP: ip, Agent: r.UserAgent()})
	s.sessions.tell("📝 Trader: yeni kayıt başvurusu #%d\n%s %s (@%s)\n%s", id, first, last, store.NormalizeUsername(req.Username), email)
	accepted()
}

func (s *Server) activate(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.sessions == nil {
		writeErr(w, http.StatusNotFound, errors.New("kayıt kapalı"))
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := decode(w, r, &req, 1<<10); err != nil || req.Token == "" || len(req.Token) > 128 {
		writeErr(w, http.StatusBadRequest, errors.New("Bağlantı geçersiz ya da süresi dolmuş"))
		return
	}
	now := time.Now()
	ip := clientIP(r)
	if !s.limits.activateIP.Allow("ip:"+clientNet(r), now) {
		tooMany(w)
		return
	}
	u, err := s.store.ActivateRegistration(auth.HashToken(req.Token), now)
	switch {
	case errors.Is(err, store.ErrNoRegistration):
		writeErr(w, http.StatusBadRequest, errors.New("Bağlantı geçersiz ya da süresi dolmuş"))
		return
	case errors.Is(err, store.ErrEmailTaken), errors.Is(err, store.ErrUsernameTaken):
		writeErr(w, http.StatusConflict, errors.New("Bu bilgilerle zaten bir hesap var, giriş yapın"))
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, say("hesap açılamadı"))
		return
	}
	s.setAccountLang(u.Owner(), s.langOf(r))
	s.store.LogAuthEvent(store.AuthEvent{Time: now, UserID: u.ID, Email: u.Email, Kind: "account_activated", IP: ip, Agent: r.UserAgent()})
	if err := s.startSession(w, r, u, now); err != nil {
		writeErr(w, http.StatusInternalServerError, say("hesap açıldı ama oturum başlatılamadı, giriş yapın"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"email": u.Email})
}

/* ── forgot / reset ─────────────────────────────────────────────────────── */

const forgotAccepted = "Bu adrese kayıtlı bir hesap varsa şifre sıfırlama bağlantısı gönderildi. Gelen kutunu (ve spam klasörünü) kontrol et."

func (s *Server) forgot(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.sessions == nil {
		writeErr(w, http.StatusNotFound, errors.New("kapalı"))
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := decode(w, r, &req, 2<<10); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz istek"))
		return
	}
	// One answer for everything below: known or unknown address, limited or
	// not, mail sent or not.
	defer writeJSON(w, http.StatusOK, map[string]any{"message": forgotAccepted})

	now := time.Now()
	ip := clientIP(r)
	email := store.NormalizeEmail(req.Email)
	if !validEmail(email) || s.mailer == nil {
		return
	}
	if !s.limits.forgotIP.Allow("ip:"+clientNet(r), now) || !s.limits.forgotPause.Allow(email, now) || !s.limits.forgotEmail.Allow(email, now) ||
		!s.limits.forgotDay.Allow(email, now) || !s.limits.forgotAll.Allow("", now) {
		return
	}
	u, err := s.store.UserByEmail(email)
	if err != nil {
		return
	}
	tok, hash, err := auth.NewSessionToken()
	if err != nil {
		return
	}
	if err := s.store.CreatePasswordReset(u.ID, hash, now, now.Add(resetTTL)); err != nil {
		log.Printf("forgot: bağlantı kaydedilemedi: %v", err)
		return
	}
	code := s.accountLang(u.Owner())
	s.mailer.Enqueue(mail.PasswordReset(code, u.Email, displayName(u), s.link("/reset", tok, code)))
	s.store.LogAuthEvent(store.AuthEvent{Time: now, UserID: u.ID, Email: u.Email, Kind: "reset_requested", IP: ip, Agent: r.UserAgent()})
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if s.sessions == nil {
		writeErr(w, http.StatusNotFound, errors.New("kapalı"))
		return
	}
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	invalid := errors.New("Bağlantı geçersiz ya da süresi dolmuş, yeni bir sıfırlama bağlantısı iste")
	if err := decode(w, r, &req, 4<<10); err != nil || req.Token == "" || len(req.Token) > 128 {
		writeErr(w, http.StatusBadRequest, invalid)
		return
	}
	now := time.Now()
	ip := clientIP(r)
	if !s.limits.resetIP.Allow("ip:"+clientNet(r), now) {
		tooMany(w)
		return
	}
	hash := auth.HashToken(req.Token)
	// Check the new password before spending the link, so a password the
	// policy refuses does not cost the user their link.
	uid, err := s.store.PasswordResetUser(hash, now)
	if err != nil {
		writeErr(w, http.StatusBadRequest, invalid)
		return
	}
	u, err := s.store.UserByID(uid)
	if err != nil {
		writeErr(w, http.StatusBadRequest, invalid)
		return
	}
	if err := auth.CheckPassword(req.Password, u.Email); err != nil {
		writeJSON(w, http.StatusBadRequest, fieldError{Error: err.Error(), Field: "password"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	pw, err := auth.HashPassword(ctx, req.Password)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("sunucu meşgul, biraz sonra tekrar deneyin"))
		return
	}
	if _, err := s.store.ConsumePasswordReset(hash, now); err != nil {
		writeErr(w, http.StatusBadRequest, invalid)
		return
	}
	// SetPassword ends every session of the account in the same transaction:
	// whoever made the owner reset their password is thrown out too.
	ended, err := s.store.SetPassword(u.ID, pw, now)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, say("şifre değiştirilemedi"))
		return
	}
	s.sessions.byAccount.Reset(accountKey(u.ID))
	s.store.LogAuthEvent(store.AuthEvent{Time: now, UserID: u.ID, Email: u.Email, Kind: "password_reset", IP: ip, Agent: r.UserAgent()})
	s.sessions.tell("🔑 Trader: şifre sıfırlandı, %d oturum kapatıldı\n%s\nIP: %s", ended, u.Email, ip)
	writeJSON(w, http.StatusOK, map[string]any{"message": "Şifren değişti. Yeni şifrenle giriş yapabilirsin."})
}

func displayName(u store.User) string {
	if u.FirstName != "" {
		return u.FirstName
	}
	if u.Username != "" {
		return u.Username
	}
	return u.Email
}

/* ── admin: review requests ─────────────────────────────────────────────── */

// requireAdmin answers 403 unless the request is from a signed-in admin.
func requireAdmin(w http.ResponseWriter, r *http.Request) *authed {
	a := authedOf(r)
	if a == nil || !a.user.IsAdmin() {
		writeErr(w, http.StatusForbidden, errors.New("bu işlem yalnız yöneticiye açık"))
		return nil
	}
	return a
}

func (s *Server) adminRegistrations(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if requireAdmin(w, r) == nil {
		return
	}
	list, err := s.store.PendingRegistrations()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if list == nil {
		list = []store.Registration{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) adminApprove(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	a := requireAdmin(w, r)
	if a == nil {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.approve(id, a.user.Email, clientIP(r))
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, store.ErrNoRegistration) {
			code = http.StatusNotFound
		} else if errors.Is(err, mail.ErrCapReached) || errors.Is(err, errNoMailer) {
			code = http.StatusServiceUnavailable
		}
		writeErr(w, code, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

var errNoMailer = errors.New("e-posta gönderimi yapılandırılmamış")

// approve sends the activation link and marks the request approved. The mail
// is queued first: if it cannot go out today, the request stays pending
// rather than becoming approved with no way for the applicant to learn it.
func (s *Server) approve(id int64, by, ip string) (map[string]any, error) {
	if s.mailer == nil {
		return nil, errNoMailer
	}
	reg, err := s.store.RegistrationByID(id)
	if err != nil {
		return nil, err
	}
	if reg.Status != store.RegPending {
		return nil, store.ErrNoRegistration
	}
	tok, hash, err := auth.NewSessionToken()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if err := s.mailer.Enqueue(mail.Activation(reg.Lang, reg.Email, reg.FirstName, s.link("/activate", tok, reg.Lang))); err != nil {
		return nil, err
	}
	if err := s.store.ApproveRegistration(id, hash, now, now.Add(activationTTL)); err != nil {
		return nil, err
	}
	s.store.LogAuthEvent(store.AuthEvent{Time: now, Email: reg.Email, Kind: "signup_approved", IP: ip, Agent: "onaylayan: " + by})
	return map[string]any{"approved": id, "email": reg.Email}, nil
}

func (s *Server) adminReject(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	a := requireAdmin(w, r)
	if a == nil {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	reg, err := s.store.RegistrationByID(id)
	if err == nil {
		err = s.store.RejectRegistration(id)
	}
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, store.ErrNoRegistration) {
			code = http.StatusNotFound
		}
		writeErr(w, code, err)
		return
	}
	s.store.LogAuthEvent(store.AuthEvent{Time: time.Now(), Email: reg.Email, Kind: "signup_rejected", IP: clientIP(r), Agent: "reddeden: " + a.user.Email})
	w.WriteHeader(http.StatusNoContent)
}
