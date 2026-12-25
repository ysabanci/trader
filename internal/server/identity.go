package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"

	"trader/internal/store"
)

// Every request that reaches a handler carries an owner, and every stored row
// is filtered by it. Where the owner comes from:
//
//   - In service, from a signed-in session (session.go). That is the only mode
//     main installs.
//   - In handler tests, from a fixed owner set with SetSoleOwner, so the API
//     can be exercised without a sign-in on every request.
//
// With neither, every request is refused: an unconfigured server is closed,
// not open. The previous default was the other way round, which is how an
// install that forgot its identity flags would have served its ledger to
// anyone who asked.

type ctxKey int

const (
	ownerCtxKey ctxKey = iota
	sessionCtxKey
	langCtxKey
)

// SetSoleOwner makes the server single-user without sign-in: everything
// belongs to owner. It exists for tests; main never calls it.
func (s *Server) SetSoleOwner(owner string) {
	s.soleOwner = owner
}

// publicPaths are reachable without a session: the sign-in page and what it
// needs to render, the sign-in call itself, and the liveness probe. Nothing
// here reveals anything about the account or the data.
var publicPaths = map[string]bool{
	"/login":        true,
	"/demo":         true,
	"/login.js":     true,
	"/register":     true,
	"/forgot":       true,
	"/reset":        true,
	"/activate":     true,
	"/authpages.js": true,
	"/style.css":    true,
	"/themes.css":   true,
	"/themeboot.js": true,
	// The typeface style.css asks for, on the sign-in pages too. Open
	// licence (SIL OFL), nothing of the account's.
	"/lib/fonts/inter-latin-wght-normal.woff2": true,
	"/lib/fonts/inter-tr-wght-normal.woff2":    true,
	// What "add to home screen" reads: the browser fetches the manifest
	// without the session's cookie, and from the sign-in page there is none.
	"/manifest.json":     true,
	"/icon-180.png":      true,
	"/icon-192.png":      true,
	"/icon-512.png":      true,
	"/icon-maskable.png": true,
	// The front page's picture, and the one a shared link shows.
	"/front.webp":  true,
	"/og.jpg":      true,
	"/favicon.ico": true, // asked for by itself, whatever the page names
	// The service worker that shows notifications. The browser checks it for
	// updates on its own, sometimes long after the session ran out.
	"/sw.js":             true,
	"/api/health":        true,
	"/api/auth/login":    true,
	"/api/auth/guest":    true,
	"/api/auth/register": true,
	"/api/auth/activate": true,
	"/api/auth/forgot":   true,
	"/api/auth/reset":    true,
}

// withOwner resolves the account once, before any handler runs, and refuses
// the request if it cannot. Handlers are then free to assume owner(r) is a
// real account rather than each having to re-check.
func (s *Server) withOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case s.sessions != nil:
			u, ss, ok := s.sessions.resolve(r)
			if !ok {
				if publicPaths[unversioned(r.URL.Path)] {
					next.ServeHTTP(w, r)
					return
				}
				s.refuse(w, r)
				return
			}
			own := u.Owner()
			if u.Role == roleGuest {
				own = s.sessions.guests.ownerOf(ss.Hash)
			} else {
				s.noteActivity(own, s.sessions.now())
			}
			if own != guestOwner { // the sample's list is its builder's
				s.seedOnce(own, s.langOf(r))
			}
			ctx := context.WithValue(r.Context(), ownerCtxKey, own)
			ctx = context.WithValue(ctx, sessionCtxKey, &authed{user: u, session: ss})
			next.ServeHTTP(w, r.WithContext(ctx))
		case s.soleOwner != "":
			s.seedOnce(s.soleOwner, s.langOf(r))
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ownerCtxKey, s.soleOwner)))
		default:
			writeErr(w, http.StatusForbidden, errors.New("kimlik doğrulama yapılandırılmamış"))
		}
	})
}

// refuse answers a request that has no session. The panel's own pages are
// redirected to the sign-in page; everything else — the API, scripts, the
// event stream — gets a bare 401, so nothing of the application is served to
// someone who has not signed in.
//
// A page asked for by its address (/journal/istatistik) carries it to the
// sign-in page as next, so signing in lands where the link pointed.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && (r.URL.Path == "/" || r.URL.Path == "/index.html") {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if r.Method == http.MethodGet && isPage(r.URL.Path) {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
		return
	}
	// A mistyped address, asked for by a person's browser: the front page
	// rather than a bare line of text.
	if r.Method == http.MethodGet && !strings.HasPrefix(r.URL.Path, "/api/") && !strings.Contains(path.Base(r.URL.Path), ".") &&
		strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeErr(w, http.StatusUnauthorized, errors.New("oturum gerekli"))
		return
	}
	http.Error(w, "oturum gerekli", http.StatusUnauthorized)
}

// safeNext is where a sign-in may send the browser: an address on this site
// ("/journal/istatistik"), never another one ("//evil.example", "/\\evil",
// "https://…"), which falls back to the app's root.
func safeNext(next string) string {
	if strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") && !strings.HasPrefix(next, "/\\") {
		return next
	}
	return "/"
}

// authed is what withOwner records about a signed-in request.
type authed struct {
	user    store.User
	session store.Session
}

func authedOf(r *http.Request) *authed {
	a, _ := r.Context().Value(sessionCtxKey).(*authed)
	return a
}

// seedOnce gives an account its starting watchlist the first time it is seen.
//
// The seen set only saves the lookup. seedWatchlist is itself a no-op once the
// account has rows, so a restart that empties the set costs one query, not a
// second seeding.
func (s *Server) seedOnce(owner, code string) {
	if owner == "" {
		return
	}
	s.seedMu.Lock()
	if s.seeded == nil {
		s.seeded = map[string]bool{}
	}
	done := s.seeded[owner]
	s.seeded[owner] = true
	s.seedMu.Unlock()
	if !done {
		s.seedWatchlist(owner, code)
	}
}

// unseed forgets an owner who will not be back.
func (s *Server) unseed(owner string) {
	s.seedMu.Lock()
	defer s.seedMu.Unlock()
	delete(s.seeded, owner)
}

// viewerKey identifies one signed-in browser for the live collectors: each
// session's open chart is tracked on its own. Without sessions (handler tests)
// the owner stands in.
func viewerKey(r *http.Request) string {
	if a := authedOf(r); a != nil {
		return "s:" + a.session.Hash
	}
	return "o:" + owner(r)
}

// owner returns the account withOwner resolved for this request.
func owner(r *http.Request) string {
	v, _ := r.Context().Value(ownerCtxKey).(string)
	return v
}

/* ── the caller's address ───────────────────────────────────────────────── */

// clientIP is the address throttling and the sign-in log are keyed on.
//
// Behind nginx every request arrives from loopback, and nginx sets
// X-Forwarded-For to the visitor's address — after restoring it from
// CF-Connecting-IP, which it accepts only from Cloudflare's ranges. The header
// is believed only when the connection itself comes from loopback: a client
// that reaches the port some other way cannot choose its own address by
// sending the header, which is how the throttle would otherwise be reset with
// every request.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			// nginx replaces the header rather than appending, so there is one
			// value; if a hop ever appends, the last entry is the one nginx wrote.
			parts := strings.Split(xff, ",")
			if v := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(v) != nil {
				return v
			}
		}
	}
	return host
}

// clientNet is what the limits count by: the address, and for IPv6 the network
// it is in. A home or a phone is handed a whole /64 and may send from any
// address of it; counted one by one, each would have an allowance of its own.
func clientNet(r *http.Request) string { return netOf(clientIP(r)) }

func netOf(addr string) string {
	ip := net.ParseIP(addr)
	if ip == nil || ip.To4() != nil {
		return addr
	}
	return ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
}

// secureRequest reports whether the browser reached us over HTTPS. Only
// loopback — nginx — is believed about it, for the same reason as clientIP.
func secureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return r.Header.Get("X-Forwarded-Proto") == "https"
	}
	return false
}
