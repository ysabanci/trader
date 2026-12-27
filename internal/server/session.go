package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"trader/internal/auth"
	"trader/internal/store"
)

// Session policy.
const (
	// sessionIdle ends a session nobody has used for a day. An open chart tab
	// keeps it alive through the event stream (see live), so this only ever
	// catches a browser that was left signed in and walked away from.
	sessionIdle = 24 * time.Hour
	// sessionMaxAge is the hard ceiling: however active, a session ends after
	// a week and the password is asked for again. It bounds how long a stolen
	// cookie is worth anything.
	sessionMaxAge = 7 * 24 * time.Hour
	// touchEvery limits how often last_seen is written: once a minute is
	// plenty for a 24-hour idle limit, and every request writing would turn
	// each chart pan into a database write.
	touchEvery = time.Minute
)

// streamRecheck is how often an open event stream re-checks its session. A
// variable so the test does not wait a minute.
var streamRecheck = time.Minute

// Cookie names. Over HTTPS the __Host- prefix makes the browser refuse the
// cookie unless it is Secure, host-only and scoped to "/", so no subdomain can
// plant or overwrite it. Plain HTTP — a local run on 127.0.0.1 — cannot carry
// a Secure cookie, so it uses an unprefixed name instead of none at all.
const (
	cookieSecure = "__Host-session"
	cookiePlain  = "trader_session"
)

// failedLogin is the uniform answer to every failed sign-in: unknown address,
// wrong password, malformed input. Telling them apart would tell a stranger
// which addresses have accounts.
const failedLogin = "E-posta veya şifre hatalı"

// Notifier delivers security notices to the owner. The Telegram
// implementation lives in internal/notify; nil means nobody is told.
type Notifier interface {
	Notify(text string)
}

type sessionManager struct {
	store  *store.Store
	now    func() time.Time
	notify Notifier

	// Two throttles, keyed separately: per account, so a botnet spread over
	// many addresses cannot guess one password faster than the account
	// allows; per client address, so one source cannot spray guesses across
	// many accounts. Neither ever locks — see auth.Throttle.
	byAccount *auth.Throttle
	byIP      *auth.Throttle

	mu       sync.Mutex
	failures int                 // failed sign-ins since the last digest
	failIPs  map[string]struct{} // distinct sources among them

	guests  *guestDesk     // who looks at the sample account (guest.go)
	tidying sync.WaitGroup // guests who left being deleted; tests wait on it
}

// EnableSessions turns sign-in on. From here every request outside
// publicPaths needs a session.
func (s *Server) EnableSessions(n Notifier) {
	s.sessions = &sessionManager{
		store:     s.store,
		now:       time.Now,
		notify:    n,
		byAccount: auth.NewThrottle(5, time.Second, 15*time.Minute, 24*time.Hour),
		byIP:      auth.NewThrottle(10, time.Second, 15*time.Minute, 24*time.Hour),
		failIPs:   map[string]struct{}{},
		guests:    newGuestDesk(),
	}
	s.limits = newSignupLimits()
}

func (m *sessionManager) tell(format string, args ...any) {
	if m.notify != nil {
		m.notify.Notify(fmt.Sprintf(format, args...))
	}
}

// token returns the session token the request carries, if any.
func sessionToken(r *http.Request) string {
	for _, name := range []string{cookieSecure, cookiePlain} {
		if c, err := r.Cookie(name); err == nil && c.Value != "" {
			return c.Value
		}
	}
	return ""
}

// resolve maps a request to its signed-in account.
func (m *sessionManager) resolve(r *http.Request) (store.User, store.Session, bool) {
	tok := sessionToken(r)
	if tok == "" || len(tok) > 128 {
		return store.User{}, store.Session{}, false
	}
	hash := auth.HashToken(tok)
	now := m.now()
	if u, ss, ok := m.guests.resolve(hash, now); ok {
		return u, ss, true
	}
	u, ss, err := m.store.SessionUser(hash, now, sessionIdle)
	if err != nil {
		if !errors.Is(err, store.ErrNoSession) {
			log.Printf("auth: oturum okunamadı: %v", err)
		}
		return store.User{}, store.Session{}, false
	}
	if now.Sub(ss.LastSeen) >= touchEvery {
		if err := m.store.TouchSession(hash, now); err == nil {
			ss.LastSeen = now
		}
	}
	return u, ss, true
}

// stillValid re-checks a session mid-request. The event stream calls it
// periodically, so "sign out everywhere" also ends streams already open, and
// so an open tab counts as activity for the idle limit.
func (m *sessionManager) stillValid(r *http.Request) bool {
	_, _, ok := m.resolve(r)
	return ok
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	c := &http.Cookie{
		Name:     cookiePlain,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		// Strict: the cookie is never attached to a request another site
		// starts — the third layer against cross-site writes, after
		// Sec-Fetch-Site and the JSON content type.
		SameSite: http.SameSiteStrictMode,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	}
	if secureRequest(r) {
		c.Name = cookieSecure
		c.Secure = true
	}
	if token == "" {
		c.MaxAge = -1
		c.Expires = time.Unix(0, 0)
	}
	http.SetCookie(w, c)
}

func clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	setSessionCookie(w, r, "", time.Time{})
	// A cookie set under the other name — a local run later reached over
	// HTTPS, or the reverse — is cleared too.
	other := &http.Cookie{Name: cookiePlain, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode}
	if !secureRequest(r) {
		other.Name, other.Secure = cookieSecure, true
	}
	http.SetCookie(w, other)
}

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}

/* ── handlers ───────────────────────────────────────────────────────────── */

func (s *Server) routeAuth(mux *http.ServeMux) {
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/guest", s.guestOpen)
	mux.HandleFunc("GET /demo", s.demoPage)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("POST /api/auth/logout-all", s.logoutAll)
	mux.HandleFunc("GET /api/auth/me", s.me)
	mux.HandleFunc("GET /api/auth/sessions", s.mySessions)
	mux.HandleFunc("POST /api/look", s.saveLook)
	s.routeSignup(mux)
	s.routeProfile(mux)
}

// loginPage serves the sign-in form, or sends someone already signed in on to
// the panel.
func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	if (authedOf(r) != nil && !isGuest(r)) || s.sessions == nil {
		// Already signed in: straight on to where the link pointed. A guest
		// comes here to sign in.
		http.Redirect(w, r, safeNext(r.URL.Query().Get("next")), http.StatusFound)
		return
	}
	noStore(w)
	r2 := r.Clone(r.Context())
	r2.URL.Path = "/login.html"
	s.assets.ServeHTTP(w, r2)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	m := s.sessions
	if m == nil {
		writeErr(w, http.StatusNotFound, errors.New("giriş kapalı"))
		return
	}
	var req struct {
		// Login is an address or a username. Email is the field the first
		// version of the page sent; it is still accepted.
		Login    string `json:"login"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &req, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New(failedLogin))
		return
	}
	now := m.now()
	ip := clientIP(r)
	ident := strings.ToLower(strings.TrimSpace(req.Login))
	if ident == "" {
		ident = strings.ToLower(strings.TrimSpace(req.Email))
	}
	if len(ident) > 254 {
		ident = ident[:254]
	}

	// The lookup is a cheap indexed read; it comes before the throttle so the
	// throttle can be keyed on the account itself. Keyed on what was typed,
	// the address and the username of one account would each get their own
	// allowance — twice the guesses.
	u, lookupErr := s.store.UserByLogin(ident)
	if lookupErr != nil && !errors.Is(lookupErr, store.ErrUserNotFound) {
		writeErr(w, http.StatusInternalServerError, say("giriş şu an yapılamıyor"))
		return
	}
	acctKey := "acct:" + ident
	if u.ID != 0 {
		acctKey = accountKey(u.ID)
	}
	ipKey := "ip:" + clientNet(r)

	// Consulted before any hashing, with the same answer whether or not the
	// account exists.
	held := m.byAccount.Wait(acctKey, now)
	if held > 0 && s.homeOf(u.ID, clientNet(r), now) {
		held = m.byAccount.Wait(here(acctKey, r), now)
	}
	if wait := max(held, m.byIP.Wait(ipKey, now)); wait > 0 {
		secs := int(wait.Round(time.Second).Seconds())
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeErr(w, http.StatusTooManyRequests, fmt.Errorf("Çok fazla deneme, %d saniye sonra tekrar deneyin", secs))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	var err error
	if u.ID == 0 {
		auth.BurnVerify(ctx, req.Password)
		err = store.ErrUserNotFound
	} else {
		err = auth.VerifyPassword(ctx, u.PasswordHash, req.Password)
	}
	if ctx.Err() != nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("sunucu meşgul, biraz sonra tekrar deneyin"))
		return
	}
	agent := r.UserAgent()
	if err != nil {
		m.byAccount.Fail(acctKey, now)
		if u.ID != 0 {
			m.byAccount.Fail(here(acctKey, r), now)
		}
		m.byIP.Fail(ipKey, now)
		m.recordFailure(ip)
		// Only failures against a real account are written down. Those are
		// bounded by the account throttle; attempts on made-up names are not,
		// and logging each would let a flood grow the database without limit
		// — and fill it with whatever an attacker typed. They are still
		// counted in the hourly digest.
		if u.ID != 0 {
			s.store.LogAuthEvent(store.AuthEvent{Time: now, UserID: u.ID, Email: u.Email, Kind: "login_fail", IP: ip, Agent: agent})
		}
		writeErr(w, http.StatusUnauthorized, errors.New(failedLogin))
		return
	}

	m.byAccount.Reset(acctKey)
	m.byAccount.Reset(here(acctKey, r))
	m.byIP.Reset(ipKey)
	if err := s.startSession(w, r, u, now); err != nil {
		writeErr(w, http.StatusInternalServerError, say("oturum açılamadı"))
		return
	}
	s.store.LogAuthEvent(store.AuthEvent{Time: now, UserID: u.ID, Email: u.Email, Kind: "login_ok", IP: ip, Agent: agent})
	m.tell("🔓 Trader'a giriş yapıldı\n%s\nIP: %s%s\nTarayıcı: %s", u.Email, ip, country(r), shortAgent(agent))
	// With the look, so that a device new to the account opens its first page in it.
	writeJSON(w, http.StatusOK, map[string]any{"email": u.Email, "look": s.lookOf(u.Owner())})
}

// startSession opens a session for u and sets its cookie. A browser signing
// in again replaces its old session rather than piling another on top; the
// account's notifications on it move to the new one — signing in again after
// a day away is no reason to stop them.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u store.User, now time.Time) error {
	tok, hash, err := auth.NewSessionToken()
	if err != nil {
		return err
	}
	expires := now.Add(sessionMaxAge)
	if err := s.store.CreateSession(store.Session{Hash: hash, UserID: u.ID, Created: now, LastSeen: now,
		Expires: expires, IP: clientIP(r), Agent: r.UserAgent()}); err != nil {
		return err
	}
	if old := sessionToken(r); old != "" {
		oldHash := auth.HashToken(old)
		if err := s.store.MovePushSubs(oldHash, hash, u.Owner()); err != nil {
			log.Printf("push: abonelikler yeni oturuma taşınamadı: %v", err)
		}
		s.store.DeleteSession(oldHash)
		s.sessions.guests.drop(oldHash)
	}
	setSessionCookie(w, r, tok, expires)
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if isGuest(r) {
		s.sessions.guests.drop(authedOf(r).session.Hash)
		s.sessions.tidying.Add(1)
		go func() {
			defer s.sessions.tidying.Done()
			s.forgetGuests()
		}()
	} else if a := authedOf(r); a != nil {
		s.store.DeleteSession(a.session.Hash)
		s.store.LogAuthEvent(store.AuthEvent{Time: time.Now(), UserID: a.user.ID, Email: a.user.Email, Kind: "logout",
			IP: clientIP(r), Agent: r.UserAgent()})
	}
	clearSessionCookies(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// logoutAll ends every session of the account, this one included. It needs no
// second confirmation: someone holding a stolen session who presses it throws
// themselves out along with everyone else.
func (s *Server) logoutAll(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	a := authedOf(r)
	if a == nil {
		writeErr(w, http.StatusUnauthorized, errors.New("oturum gerekli"))
		return
	}
	n, err := s.store.DeleteUserSessions(a.user.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.store.LogAuthEvent(store.AuthEvent{Time: time.Now(), UserID: a.user.ID, Email: a.user.Email, Kind: "logout_all",
		IP: clientIP(r), Agent: r.UserAgent()})
	if s.sessions != nil {
		s.sessions.tell("🔒 Trader: tüm oturumlar kapatıldı (%d)\n%s\nIP: %s", n, a.user.Email, clientIP(r))
	}
	clearSessionCookies(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ended": n})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	a := authedOf(r)
	if a == nil {
		writeErr(w, http.StatusUnauthorized, errors.New("oturum gerekli"))
		return
	}
	if isGuest(r) {
		writeJSON(w, http.StatusOK, map[string]any{"guest": true, "sample": inSample(r), "role": roleGuest, "email": "",
			"sessionExpires": a.session.Expires, "created": a.session.Created})
		return
	}
	out := map[string]any{
		"email": a.user.Email, "username": a.user.Username,
		"firstName": a.user.FirstName, "lastName": a.user.LastName,
		"role": a.user.Role, "sessionExpires": a.session.Expires, "created": a.user.Created,
		"look": s.lookOf(a.user.Owner()),
	}
	if a.user.IsAdmin() {
		if n, err := s.store.CountPending(); err == nil {
			out["pendingRegistrations"] = n
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) mySessions(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	a := authedOf(r)
	if a == nil {
		writeErr(w, http.StatusUnauthorized, errors.New("oturum gerekli"))
		return
	}
	list, err := s.store.SessionsFor(a.user.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	type row struct {
		store.Session
		Device  string `json:"device"`
		Current bool   `json:"current"`
	}
	out := make([]row, 0, len(list))
	for _, ss := range list {
		out = append(out, row{Session: ss, Device: device(ss.Agent), Current: ss.Hash == a.session.Hash})
	}
	writeJSON(w, http.StatusOK, out)
}

/* ── housekeeping and the failure digest ───────────────────────────────── */

// here is an account's key for the wrong passwords given from this network.
func here(acctKey string, r *http.Request) string { return acctKey + "@" + clientNet(r) }

// homeOf reports whether the account signed in from this network in the last
// three months. The wait on an account is there for guesses from many places;
// its owner, at a place they signed in from, waits only for the wrong passwords
// given there (here), or anyone could keep them out by guessing.
func (s *Server) homeOf(userID int64, network string, now time.Time) bool {
	if userID == 0 {
		return false
	}
	addrs, err := s.store.LoginAddresses(userID, now.AddDate(0, -3, 0), 50)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(addrs, func(a string) bool { return netOf(a) == network })
}

func (m *sessionManager) recordFailure(ip string) {
	m.mu.Lock()
	m.failures++
	if len(m.failIPs) < 10000 {
		m.failIPs[ip] = struct{}{}
	}
	m.mu.Unlock()
}

// digestThreshold is how many failures in an hour are worth a message. A
// mistyped password or two is not news; a stream of guesses is.
const digestThreshold = 5

// RunAuthHousekeeping sends the hourly failure digest and prunes expired
// sessions and old log entries until ctx ends.
func (s *Server) RunAuthHousekeeping(ctx context.Context) {
	m := s.sessions
	if m == nil {
		return
	}
	digest := time.NewTicker(time.Hour)
	defer digest.Stop()
	prune := time.NewTicker(6 * time.Hour)
	defer prune.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-digest.C:
			m.flushDigest()
		case <-prune.C:
			now := m.now()
			s.store.PruneSessions(now, sessionIdle)
			s.store.PruneAuthEvents(now, 180*24*time.Hour)
			s.store.PruneRegistrations(now, pendingKeep)
			s.store.PrunePasswordResets(now)
			s.store.PruneActivity(now, activityKeep)
		}
	}
}

func (m *sessionManager) flushDigest() {
	m.mu.Lock()
	n, ips := m.failures, len(m.failIPs)
	m.failures = 0
	m.failIPs = map[string]struct{}{}
	m.mu.Unlock()
	if n >= digestThreshold {
		m.tell("⚠️ Trader: son 1 saatte %d başarısız giriş denemesi (%d farklı IP)", n, ips)
	}
}

// country reads the visitor's country from Cloudflare's header, for the
// notice only. It is not trusted for anything.
func country(r *http.Request) string {
	if c := strings.TrimSpace(r.Header.Get("CF-IPCountry")); len(c) == 2 {
		return " (" + c + ")"
	}
	return ""
}

// shortAgent reduces a User-Agent to "browser on platform" for a message.
func shortAgent(ua string) string {
	browser := "bilinmeyen tarayıcı"
	for _, b := range []struct{ key, name string }{
		{"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"},
		{"Chrome/", "Chrome"}, {"Safari/", "Safari"}, {"curl/", "curl"},
	} {
		if strings.Contains(ua, b.key) {
			browser = b.name
			break
		}
	}
	platform := ""
	for _, p := range []struct{ key, name string }{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"},
		{"Mac OS X", "Mac"}, {"Windows", "Windows"}, {"Linux", "Linux"},
	} {
		if strings.Contains(ua, p.key) {
			platform = " / " + p.name
			break
		}
	}
	return browser + platform
}
