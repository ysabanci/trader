// Package health keeps how each part of the service last fared, for the
// administrator's Sistem page: the news sources, Telegram, mail, push, the
// backups, the price poller. Each part reports as it works — a success, a
// warning, a failure — and the page reads them all at once.
//
// Before this the only record was the log: a news source refused for weeks,
// or a push service that kept failing, was seen by no one.
package health

import (
	"strconv"
	"strings"
	"sync"
	"time"
)

// State is how a part is doing.
type State string

const (
	Unknown State = "unknown" // nothing reported since the start
	OK      State = "ok"
	Warn    State = "warn" // working, with something to look at
	Fail    State = "fail"
	Off     State = "off" // not set up on this server
)

// Groups of the page, in its order.
const (
	GroupServer   = "Sunucu"
	GroupData     = "Veri"
	GroupNotify   = "Bildirim"
	GroupNews     = "Haberler"
	GroupAccounts = "Hesaplar"
)

// Groups lists the groups in the page's order.
var Groups = []string{GroupServer, GroupData, GroupNotify, GroupNews, GroupAccounts}

// Check is one part's line on the page.
type Check struct {
	Key     string    `json:"key"`
	Group   string    `json:"group"`
	Name    string    `json:"name"`
	State   State     `json:"state"`
	Detail  string    `json:"detail,omitempty"`
	LastOK  time.Time `json:"lastOk,omitzero"`
	LastErr time.Time `json:"lastErr,omitzero"`
	Err     string    `json:"err,omitempty"` // the last failure's message
}

type entry struct {
	Check
	stale time.Duration // a success older than this counts as a failure; 0: never
}

// Board holds the checks. A nil *Board takes reports and drops them, so a
// part can report whether or not the service gave it a board.
type Board struct {
	mu     sync.Mutex
	now    func() time.Time
	checks map[string]*entry
	order  []string
}

// New returns an empty board.
func New() *Board {
	return &Board{now: time.Now, checks: map[string]*entry{}}
}

// Define names a check and places it, in the order of the calls, before
// anything is reported: the page lists it as unknown until then. A success
// older than staleAfter is shown as a failure — a backup that stopped
// reports nothing, and only its age says so. Defining again keeps what was
// reported.
func (b *Board) Define(key, group, name string, staleAfter time.Duration) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.entry(key)
	e.Group, e.Name, e.stale = group, name, staleAfter
}

// OK records a success.
func (b *Board) OK(key, detail string) {
	b.report(key, OK, detail, "")
}

// Warn records that a part works with something to look at: a news source
// that turned a request down, the day's mail limit reached.
func (b *Board) Warn(key, detail string) {
	b.report(key, Warn, detail, "")
}

// Fail records a failure. The last success stays, so the page can say how
// long the part has been failing.
func (b *Board) Fail(key string, err error) {
	msg := "hata"
	if err != nil {
		msg = err.Error()
	}
	b.report(key, Fail, "", msg)
}

// Off records that a part is not set up here: no Telegram token, no mail key.
func (b *Board) Off(key, detail string) {
	b.report(key, Off, detail, "")
}

// Prune takes off the page every check whose key starts with prefix and
// that keep turns down: a news source switched off is no longer a line.
func (b *Board) Prune(prefix string, keep func(key string) bool) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	order := b.order[:0]
	for _, k := range b.order {
		if strings.HasPrefix(k, prefix) && !keep(k) {
			delete(b.checks, k)
			continue
		}
		order = append(order, k)
	}
	b.order = order
}

func (b *Board) report(key string, st State, detail, errMsg string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.entry(key)
	now := b.now()
	e.State = st
	switch st {
	case OK:
		e.LastOK, e.Detail = now, detail
	case Fail:
		e.LastErr, e.Err = now, errMsg
	case Warn:
		e.LastErr, e.Err = now, detail
	default:
		e.Detail = detail
	}
}

func (b *Board) entry(key string) *entry {
	e := b.checks[key]
	if e == nil {
		e = &entry{Check: Check{Key: key, Name: key, State: Unknown}}
		b.checks[key] = e
		b.order = append(b.order, key)
	}
	return e
}

// Snapshot returns every check in the order they were defined, a success
// older than its check allows shown as a failure.
func (b *Board) Snapshot() []Check {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	out := make([]Check, 0, len(b.order))
	for _, k := range b.order {
		e := b.checks[k]
		c := e.Check
		if e.stale > 0 && (c.State == OK || c.State == Warn) && !c.LastOK.IsZero() && now.Sub(c.LastOK) > e.stale {
			c.State = Fail
			c.Err = "son başarı " + Ago(now.Sub(c.LastOK)) + " önce"
		}
		out = append(out, c)
	}
	return out
}

// Ago says a duration the way the page does: "45 sn", "12 dk", "3 sa", "2 gün".
func Ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return strconv.Itoa(int(d/time.Second)) + " sn"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + " dk"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + " sa"
	default:
		return strconv.Itoa(int(d/(24*time.Hour))) + " gün"
	}
}
