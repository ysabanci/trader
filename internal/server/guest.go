package server

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"trader/internal/auth"
	"trader/internal/market"
	"trader/internal/store"
)

// A guest looks around the panel without an account: the sign-in page's
// "Hesap açmadan dene" opens the sample account (guestsample.go), which every
// guest shares and none can change.
//
// What keeps that safe on a small server open to anyone:
//
//   - Reads are listed (guestReads), and so are the few writes that change
//     nothing stored (guestPosts). Anything else, a path added later too, is
//     refused until it is put on a list.
//   - Only the sample's own symbols are read, back to guestBars bars: a
//     visitor cannot make the server download and keep whatever they name.
//   - Guests are few at a time (maxGuests), an address opens few an hour
//     (guestsPerIP), and each is gone soon after its page closes.
//
// Nothing about a guest is written down but that there was one (the day's
// count, store/activity.go). The session is a hash in memory, and the address
// only counts towards its hourly limit, in memory as well.

// guestOwner is what the sample account's rows are filed under. No account
// can have it: theirs are "user:" and a number.
const guestOwner = "guest"

// roleGuest is a guest's role. It is never stored, so no account has it.
const roleGuest = "guest"

// CodeGuest marks a refusal that an account of one's own would lift.
const CodeGuest = "guest"

const (
	maxGuests   = 40
	guestsPerIP = 10 // an hour
	guestMaxAge = 2 * time.Hour
	// guestIdle drops a guest whose page closed; an open one asks again every
	// minute through its stream (streamRecheck).
	guestIdle = 10 * time.Minute
	// guestBars is how far back a guest's chart goes, in bars of its own
	// timeframe: past what the page loads at first, short of filling the
	// disk with years of one-minute bars.
	guestBars = 5000
)

const (
	msgGuestWrite  = "Örnek hesapta değişiklik yapılamaz; kendi hesabını açınca her şey açılır."
	msgGuestSymbol = "Örnek hesapta yalnız izleme listesindeki semboller açılır; hepsi için kayıt ol."
	msgGuestPast   = "Örnek hesapta bu kadar geriye gidilmez; kayıt olunca bütün geçmiş açılır."
)

var (
	errGuestsFull = errors.New("örnek hesap şu an dolu; birkaç dakika sonra tekrar dene")
	errGuestsMany = errors.New("bu bağlantıdan çok fazla örnek oturum açıldı; bir saat sonra tekrar dene")
)

/* ── sessions ───────────────────────────────────────────────────────────── */

type guest struct {
	id              int64
	opened, touched time.Time
}

// guestDesk holds the guests' sessions, by the hash of their token.
type guestDesk struct {
	byIP *auth.Window

	mu     sync.Mutex
	last   int64
	guests map[string]*guest
}

func newGuestDesk() *guestDesk {
	return &guestDesk{byIP: auth.NewWindow(guestsPerIP, time.Hour), guests: map[string]*guest{}}
}

func (d *guestDesk) sweep(now time.Time) {
	for h, g := range d.guests {
		if now.Sub(g.opened) >= guestMaxAge || now.Sub(g.touched) >= guestIdle {
			delete(d.guests, h)
		}
	}
}

// open starts a guest's session and returns the token its cookie carries.
func (d *guestDesk) open(ip string, now time.Time) (string, time.Time, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sweep(now)
	if len(d.guests) >= maxGuests {
		return "", time.Time{}, errGuestsFull
	}
	if !d.byIP.Allow(ip, now) {
		return "", time.Time{}, errGuestsMany
	}
	tok, hash, err := auth.NewSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	d.last++
	d.guests[hash] = &guest{id: -d.last, opened: now, touched: now}
	return tok, now.Add(guestMaxAge), nil
}

// resolve is the guest behind a token's hash. Its user id is negative, so
// its request limits (ratelimit.go) are its own and no account's.
func (d *guestDesk) resolve(hash string, now time.Time) (store.User, store.Session, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	g := d.guests[hash]
	if g == nil {
		return store.User{}, store.Session{}, false
	}
	if now.Sub(g.opened) >= guestMaxAge || now.Sub(g.touched) >= guestIdle {
		delete(d.guests, hash)
		return store.User{}, store.Session{}, false
	}
	g.touched = now
	return store.User{ID: g.id, Role: roleGuest},
		store.Session{Hash: hash, UserID: g.id, Created: g.opened, LastSeen: now, Expires: g.opened.Add(guestMaxAge)}, true
}

// count is how many guests are in now.
func (d *guestDesk) count(now time.Time) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sweep(now)
	return len(d.guests)
}

func (d *guestDesk) drop(hash string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.guests, hash)
}

// isGuest reports whether r comes from the sample account.
func isGuest(r *http.Request) bool {
	a := authedOf(r)
	return a != nil && a.user.Role == roleGuest
}

// guestOpen is the sign-in page's "Hesap açmadan dene". Someone already
// signed in keeps their own session: the button is no way to lose it.
func (s *Server) guestOpen(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if authedOf(r) != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if s.sessions == nil || !s.guestReady.Load() {
		writeErr(w, http.StatusServiceUnavailable, errors.New("örnek hesap şu an açık değil; biraz sonra tekrar dene"))
		return
	}
	tok, expires, err := s.sessions.guests.open(clientIP(r), s.sessions.now())
	switch {
	case errors.Is(err, errGuestsFull):
		writeErr(w, http.StatusServiceUnavailable, err)
		return
	case errors.Is(err, errGuestsMany):
		writeErr(w, http.StatusTooManyRequests, err)
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.store.CountGuest(userDay(s.sessions.now())); err != nil {
		log.Printf("örnek hesap sayılamadı: %v", err)
	}
	setSessionCookie(w, r, tok, expires)
	w.WriteHeader(http.StatusNoContent)
}

// demoPage is the address to share: /demo opens the sample account in one
// step. The sign-in page it lands on asks for it (login.js).
func (s *Server) demoPage(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	to := "/login?demo"
	if authedOf(r) != nil {
		to = "/"
	}
	http.Redirect(w, r, to, http.StatusFound)
}

/* ── what a guest may ask ───────────────────────────────────────────────── */

// guestReads are the API's GET paths open to a guest. True: the path reads
// prices for its symbol, which has to be one of the sample's.
var guestReads = map[string]bool{
	"/api/alerts": false, "/api/alerts/ict": false, "/api/alerts/levels": true,
	"/api/auth/me": false, "/api/book/export": false, "/api/book/settings": false,
	"/api/calendar": false, "/api/candles": true, "/api/demo": false, "/api/demo/trials": false, "/api/drawings": false,
	"/api/health": false, "/api/ict": true, "/api/instrument": true,
	"/api/journal": false, "/api/journal/markers": false, "/api/journal/setups": false, "/api/journal/summary": false,
	"/api/keylevels": true, "/api/live": false, "/api/meta": false,
	"/api/news": false, "/api/news/sources": false, "/api/news/trending": false,
	"/api/portfolio": false, "/api/trades": false,
	"/api/prop/account": false, "/api/prop/presets": false, "/api/prop/profiles": false, "/api/prop/zones": false,
	"/api/quote": true, "/api/resolve": true, "/api/snapshots": false, "/api/symbols": false, "/api/watchlist": false,
}

// guestPosts are the POST paths that store nothing: which charts the page
// shows (chartActive checks their symbols), a position's size, signing out.
var guestPosts = map[string]bool{
	"/api/chart/active": true, "/api/instrument/size": true, "/api/auth/logout": true,
}

var guestSymbols = func() map[string]bool {
	m := map[string]bool{}
	for _, sym := range defaultWatchlist {
		m[sym] = true
	}
	return m
}()

// guestSymbol reports whether a guest may read ref's prices.
func (s *Server) guestSymbol(ref string) bool {
	canon, err := s.feed.Canonical(strings.TrimSpace(ref))
	return err == nil && guestSymbols[canon]
}

// guestGate refuses a guest whatever is not listed above. It runs inside
// withOwner; everyone else passes straight through.
func (s *Server) guestGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isGuest(r) {
			next.ServeHTTP(w, r)
			return
		}
		p := r.URL.Path
		read := r.Method == http.MethodGet || r.Method == http.MethodHead
		switch {
		case publicPaths[unversioned(p)], read && !strings.HasPrefix(p, "/api/"), r.Method == http.MethodPost && guestPosts[p]:
		case read:
			priced, ok := guestReads[p]
			if !ok {
				refuseGuest(w, msgGuestWrite)
				return
			}
			q := r.URL.Query()
			if sym := q.Get("symbol"); priced && sym != "" && !s.guestSymbol(sym) {
				refuseGuest(w, msgGuestSymbol)
				return
			}
			// A replay's moment ("at") reads the bars around it.
			if at, err := strconv.ParseInt(q.Get("at"), 10, 64); err == nil && time.Since(time.Unix(at, 0)) > guestReplay {
				refuseGuest(w, msgGuestPast)
				return
			}
		default:
			refuseGuest(w, msgGuestWrite)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// guestReplay is how old a replay's moment may be for a guest.
const guestReplay = 60 * 24 * time.Hour

func refuseGuest(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusForbidden, map[string]string{"error": msg, "code": CodeGuest})
}

// guestWindow keeps the candles a guest asks for within guestBars of now.
// ok is false when all of them are older: the chart's history ends there.
func guestWindow(iv market.Interval, start, end, now time.Time) (time.Time, bool) {
	oldest := now.Add(-guestBars * iv.Duration())
	if start.Before(oldest) {
		start = oldest
	}
	return start, start.Before(end)
}
