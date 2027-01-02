package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"trader/internal/auth"
	"trader/internal/market"
	"trader/internal/store"
)

// A guest uses the panel without an account. The sign-in page's "Hesap açmadan
// dene" gives a visitor an account of their own for a day, empty as a new one
// is: they pick a firm, start a demo, trade, draw, set an alert and keep a
// journal, and all of it goes when their time is up. "Dolu hâlini gör" opens the
// sample account instead (guestsample.go), which every such guest shares and
// none can change.
//
// What keeps that safe on a small server open to anyone:
//
//   - Reads are listed (guestReads), and so are the writes (guestPosts for the
//     sample, guestWrites for an account of their own). Anything else, a path
//     added later too, is refused until it is put on a list. Nothing a guest
//     does reaches a phone, another address or an administrator.
//   - Only the starting watchlist's symbols are read, back to guestBars bars: a
//     visitor cannot make the server download and keep whatever they name.
//   - Guests are few at a time (maxGuests with a page open), an address opens few
//     an hour (guestsPerIP), and what one can write is bounded (guestRows).
//   - An account of their own is deleted a while after its page was last open
//     (guestIdle), a day after it began at the latest, and when they sign out.
//
// No guest is written down but as one more in the day's count (store/
// activity.go). The session is a hash in memory, the address only counts
// towards its hourly limit, in memory as well, and what they made is filed under
// a name made up for it.

// guestOwner is what the sample account's rows are filed under, and
// guestPrefix begins the owner of a guest's own. No account can have either:
// theirs are "user:" and a number.
const (
	guestOwner  = "guest"
	guestPrefix = store.GuestPrefix
)

// roleGuest is a guest's role. It is never stored, so no account has it.
const roleGuest = "guest"

// CodeGuest marks a refusal that an account of one's own would lift.
const CodeGuest = "guest"

const (
	// maxGuests bounds the guests with a page open at once: one whose page asked
	// within guestLive has it open, since its stream asks every minute
	// (streamRecheck). maxGuestKept bounds the ones remembered, open or not; past
	// it the longest away goes.
	maxGuests    = 40
	guestLive    = 3 * time.Minute
	maxGuestKept = 200
	guestsPerIP  = 10 // an hour
	guestMaxAge  = 24 * time.Hour
	guestIdle    = 3 * time.Hour
	// The sample has nothing of the guest's to keep: it goes with its page.
	sampleMaxAge = 2 * time.Hour
	sampleIdle   = 10 * time.Minute
	// guestBars is how far back a guest's chart goes, in bars of its own
	// timeframe: past what the page loads at first, short of filling the
	// disk with years of one-minute bars.
	guestBars = 5000
	// guestRows is how much one guest can write down, and maxGuestBody the
	// longest single thing.
	guestRows    = 500
	maxGuestBody = 64 << 10
)

const (
	msgGuestWrite  = "Örnek hesapta değişiklik yapılamaz; kendi hesabını açınca her şey açılır."
	msgGuestNeeds  = "Bunun için hesap gerekir; kayıt olunca açılır."
	msgGuestFull   = "Deneme hesabında yer kalmadı; kayıt olunca bu sınır kalkar."
	msgGuestSymbol = "Hesap açmadan yalnız izleme listesindeki semboller açılır; hepsi için kayıt ol."
	msgGuestPast   = "Hesap açmadan bu kadar geriye gidilmez; kayıt olunca bütün geçmiş açılır."
)

var (
	errGuestsFull = errors.New("şu an çok fazla ziyaretçi var; birkaç dakika sonra tekrar dene")
	errGuestsMany = errors.New("bu bağlantıdan çok fazla deneme oturumu açıldı; bir saat sonra tekrar dene")
)

/* ── sessions ───────────────────────────────────────────────────────────── */

type guest struct {
	id              int64
	owner           string // guestOwner in the sample account
	opened, touched time.Time
}

func (g *guest) sample() bool { return g.owner == guestOwner }

func (g *guest) over(now time.Time) bool {
	if g.sample() {
		return now.Sub(g.opened) >= sampleMaxAge || now.Sub(g.touched) >= sampleIdle
	}
	return now.Sub(g.opened) >= guestMaxAge || now.Sub(g.touched) >= guestIdle
}

func (g *guest) expires() time.Time {
	if g.sample() {
		return g.opened.Add(sampleMaxAge)
	}
	return g.opened.Add(guestMaxAge)
}

// guestDesk holds the guests' sessions, by the hash of their token.
type guestDesk struct {
	byIP *auth.Window

	mu     sync.Mutex
	last   int64
	guests map[string]*guest
	// gone are the owners whose guest has left and whose rows are still there.
	gone []string
}

func newGuestDesk() *guestDesk {
	return &guestDesk{byIP: auth.NewWindow(guestsPerIP, time.Hour), guests: map[string]*guest{}}
}

func (d *guestDesk) removeLocked(hash string) {
	if g := d.guests[hash]; g != nil {
		delete(d.guests, hash)
		if !g.sample() {
			d.gone = append(d.gone, g.owner)
		}
	}
}

func (d *guestDesk) sweep(now time.Time) {
	for h, g := range d.guests {
		if g.over(now) {
			d.removeLocked(h)
		}
	}
}

// left hands over the owners whose guests have gone, once.
func (d *guestDesk) left(now time.Time) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sweep(now)
	out := d.gone
	d.gone = nil
	return out
}

func (d *guestDesk) liveLocked(now time.Time) (n int) {
	for _, g := range d.guests {
		if now.Sub(g.touched) < guestLive {
			n++
		}
	}
	return n
}

// open starts a guest's session, in the sample account or in one of their own,
// and returns the token its cookie carries.
func (d *guestDesk) open(ip string, sample bool, now time.Time) (string, time.Time, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sweep(now)
	if d.liveLocked(now) >= maxGuests {
		return "", time.Time{}, errGuestsFull
	}
	if !d.byIP.Allow(ip, now) {
		return "", time.Time{}, errGuestsMany
	}
	tok, hash, err := auth.NewSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	for len(d.guests) >= maxGuestKept {
		oldest := ""
		for h, g := range d.guests {
			if oldest == "" || g.touched.Before(d.guests[oldest].touched) {
				oldest = h
			}
		}
		d.removeLocked(oldest)
	}
	d.last++
	g := &guest{id: -d.last, owner: guestPrefix + hash[:16], opened: now, touched: now}
	if sample {
		g.owner = guestOwner
	}
	d.guests[hash] = g
	return tok, g.expires(), nil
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
	if g.over(now) {
		d.removeLocked(hash)
		return store.User{}, store.Session{}, false
	}
	g.touched = now
	return store.User{ID: g.id, Role: roleGuest},
		store.Session{Hash: hash, UserID: g.id, Created: g.opened, LastSeen: now, Expires: g.expires()}, true
}

// ownerOf is what the rows of the guest behind a token's hash are filed under.
func (d *guestDesk) ownerOf(hash string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if g := d.guests[hash]; g != nil {
		return g.owner
	}
	return guestOwner
}

// count is how many guests have a page open now.
func (d *guestDesk) count(now time.Time) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sweep(now)
	return d.liveLocked(now)
}

func (d *guestDesk) drop(hash string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.removeLocked(hash)
}

// isGuest reports whether r comes from someone without an account.
func isGuest(r *http.Request) bool {
	a := authedOf(r)
	return a != nil && a.user.Role == roleGuest
}

// inSample reports whether r comes from the sample account.
func inSample(r *http.Request) bool { return isGuest(r) && owner(r) == guestOwner }

// forgetGuests deletes what the guests who have gone left behind. One run at a
// time: when it returns, all of those are done.
func (s *Server) forgetGuests() {
	s.guestSweep.Lock()
	defer s.guestSweep.Unlock()
	owners := s.sessions.guests.left(s.sessions.now())
	for _, own := range owners {
		if err := s.store.ClearOwner(own); err != nil {
			log.Printf("ziyaretçinin kayıtları silinemedi: %v", err)
			continue
		}
		if s.demo != nil {
			s.demo.Forget(own)
		}
		s.unseed(own)
	}
	if len(owners) == 0 {
		return
	}
	if s.alerts != nil {
		s.alerts.Reload()
	}
	s.liveSymbolsChanged("")
}

// guestHousekeeping runs forgetGuests every minute until ctx ends.
func (s *Server) guestHousekeeping(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.forgetGuests()
		}
	}
}

// guestOpen is the sign-in page's "Hesap açmadan dene", and with sample set its
// "Dolu hâlini gör". Someone already signed in keeps their own session: the
// button is no way to lose it.
func (s *Server) guestOpen(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if authedOf(r) != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var req struct {
		Sample bool `json:"sample"`
	}
	if err := decode(w, r, &req, 1<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if s.sessions == nil || !s.guestsOn.Load() {
		writeErr(w, http.StatusServiceUnavailable, errors.New("hesap açmadan deneme şu an kapalı; biraz sonra tekrar dene"))
		return
	}
	if req.Sample && !s.guestReady.Load() {
		writeErr(w, http.StatusServiceUnavailable, errors.New("örnek hesap şu an hazır değil; biraz sonra tekrar dene"))
		return
	}
	tok, expires, err := s.sessions.guests.open(clientNet(r), req.Sample, s.sessions.now())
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
		log.Printf("ziyaretçi sayılamadı: %v", err)
	}
	setSessionCookie(w, r, tok, expires)
	w.WriteHeader(http.StatusNoContent)
}

// demoPage is the address to share: /demo lets a visitor in in one step. The
// sign-in page it lands on asks for it (login.js).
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
	"/api/calendar": false, "/api/candles": true, "/api/demo": false, "/api/demo/day": false, "/api/demo/trials": false, "/api/drawings": false,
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

// guestWrites are the changes a guest makes in an account of their own, by
// method and path. Left out is what reaches past it: messages to a phone, feeds
// and pages the server would fetch, pictures and workbooks, a backtest's work.
var guestWrites = func() map[string]bool {
	m := map[string]bool{}
	for _, line := range strings.Fields(`
		POST:/api/demo/start POST:/api/demo/count POST:/api/demo/pick POST:/api/demo/next POST:/api/demo/leave POST:/api/demo/reset POST:/api/demo/fees
		POST:/api/demo/payout
		DELETE:/api/demo/trials/{id}
		POST:/api/demo/orders POST:/api/demo/orders/{id} DELETE:/api/demo/orders/{id} POST:/api/demo/positions/{id} POST:/api/demo/positions/{id}/close
		POST:/api/demo/positions/{id}/follow POST:/api/demo/close
		POST:/api/prop/profiles DELETE:/api/prop/profiles/{id} POST:/api/prop/account DELETE:/api/prop/account
		POST:/api/alerts PATCH:/api/alerts DELETE:/api/alerts
		POST:/api/watchlist DELETE:/api/watchlist POST:/api/watchlist/favorite POST:/api/watchlist/order
		PUT:/api/drawings DELETE:/api/drawings
		POST:/api/journal DELETE:/api/journal/{id} POST:/api/book/settings
		POST:/api/calendar/prefs POST:/api/news/favorite POST:/api/news/sources/enabled`) {
		m[strings.Replace(line, ":", " ", 1)] = true
	}
	return m
}()

var numberInPath = regexp.MustCompile(`/\d+(/|$)`)

// guestWrite says whether a guest's own account takes this change, and refuses
// it if not: not a listed one, about a symbol that is not theirs to open, or one
// more than there is room for.
func (s *Server) guestWrite(w http.ResponseWriter, r *http.Request) bool {
	if !guestWrites[r.Method+" "+numberInPath.ReplaceAllString(r.URL.Path, "/{id}$1")] {
		refuseGuest(w, msgGuestNeeds)
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxGuestBody))
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, errors.New("istek çok büyük"))
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var named struct {
		Symbol string `json:"symbol"`
	}
	// Read as the handlers read it, the first value and no further: a stricter
	// reading would miss a symbol that one of them then takes.
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&named); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz istek"))
		return false
	}
	for _, sym := range []string{named.Symbol, r.URL.Query().Get("symbol")} {
		if sym != "" && r.Method != http.MethodDelete && !s.guestSymbol(sym) {
			refuseGuest(w, msgGuestSymbol)
			return false
		}
	}
	if r.Method == http.MethodDelete || strings.HasSuffix(r.URL.Path, "/close") {
		return true
	}
	if n, err := s.store.OwnerRows(owner(r)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return false
	} else if n >= guestRows {
		refuseGuest(w, msgGuestFull)
		return false
	}
	return true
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
				refuseGuest(w, msgGuestNeeds)
				return
			}
			q := r.URL.Query()
			for _, name := range []string{"symbol", "smt"} {
				sym := q.Get(name)
				if priced && sym != "" && !(name == "smt" && (sym == "auto" || sym == "off")) && !s.guestSymbol(sym) {
					refuseGuest(w, msgGuestSymbol)
					return
				}
			}
			// A replay's moment ("at") reads the bars around it.
			if at, err := strconv.ParseInt(q.Get("at"), 10, 64); err == nil && time.Since(time.Unix(at, 0)) > guestReplay {
				refuseGuest(w, msgGuestPast)
				return
			}
		case inSample(r):
			refuseGuest(w, msgGuestWrite)
			return
		default:
			if !s.guestWrite(w, r) {
				return
			}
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
