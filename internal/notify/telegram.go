// Package notify sends the owner's notices over Telegram: to their own chat,
// to a group, or both — chosen per kind of message.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"trader/internal/health"
)

// Kinds of message. Each goes to the chats its Route names.
const (
	KindAlert    = "alert"    // price, line and zone alerts
	KindSweep    = "sweep"    // ChartGo sweep alerts
	KindICT      = "ict"      // ICT events on a watched symbol: MSS, CISD, SMT, CRT
	KindLiq      = "liq"      // price entering an estimated liquidation zone
	KindNews     = "news"     // economic calendar warnings
	KindDemo     = "demo"     // demo account fills, stops and targets
	KindWeek     = "week"     // Sunday evening: how the week's trades went
	KindSecurity = "security" // sign-ins, password changes, sign-up requests
	KindSystem   = "system"   // the server's own health: the database's size, the disk, the Sistem page's failures
)

// Kinds lists every kind, in the order the settings show them.
var Kinds = []string{KindAlert, KindSweep, KindICT, KindLiq, KindNews, KindDemo, KindWeek, KindSecurity, KindSystem}

// Route is where one kind of message goes.
type Route struct {
	Private bool `json:"private"` // the owner's own chat
	Group   bool `json:"group"`   // the group, when one is set up
}

// Routes maps each kind to its route.
type Routes map[string]Route

// DefaultRoutes sends everything to the owner and alerts to the group too.
// The ICT and liquidation messages were asked for by the owner, for the
// owner; security notices carry e-mail and IP addresses. These stay out of
// the group until someone puts them there.
func DefaultRoutes() Routes {
	return Routes{
		KindAlert:    {Private: true, Group: true},
		KindSweep:    {Private: true, Group: true},
		KindICT:      {Private: true},
		KindLiq:      {Private: true},
		KindNews:     {Private: true},
		KindDemo:     {Private: true},
		KindWeek:     {Private: true},
		KindSecurity: {Private: true},
		KindSystem:   {Private: true},
	}
}

// Normalize rejects kinds it does not know and fills the ones left out with
// their defaults, so a saved setting outlives a kind added later.
func (r Routes) Normalize() (Routes, error) {
	out := DefaultRoutes()
	for k, v := range r {
		if !slices.Contains(Kinds, k) {
			return nil, fmt.Errorf("bilinmeyen bildirim türü %q", k)
		}
		out[k] = v
	}
	return out, nil
}

// The chats a message can go to: the owner's, the group, or one an account
// linked, written toChat and its id.
const (
	toPrivate = "private"
	toGroup   = "group"
	toChat    = "chat:"
)

type message struct{ to, text string }

// Telegram posts messages through a bot to the owner's chat and, when one is
// set up, a group.
//
// Sending never blocks the caller: a sign-in must not wait on, or fail
// because of, Telegram. Messages go into a small hand-over queue that one
// goroutine drains into the outbox; if the queue is full the message is
// dropped and logged. The alternative — blocking — would let a flood of
// failed logins stall real ones.
//
// The outbox keeps every message until Telegram has it. A dropped
// connection or a 5xx is tried again later, a little later each time; a rate
// limit waits as long as Telegram says; a refusal that will not change (no
// such chat, the bot blocked) is logged and given up. A message that waited
// long is marked as late, and one that waited too long is not sent at all: a
// price alert half a day old says something that is no longer true.
type Telegram struct {
	token string
	api   string
	hc    *http.Client
	queue chan message
	box   Outbox
	wake  chan struct{}

	// For tests: the clock, how long a failed message waits before its
	// next try, and how often the outbox is looked at without a new message.
	now   func() time.Time
	delay func(attempts int) time.Duration
	tick  time.Duration

	pausedUntil time.Time // a rate limit stops every send until then

	// health is told how each send went (SetHealth): a message waiting for
	// another try is a warning, one given up on a failure. Atomic: the
	// sender is already running when it is given.
	health atomic.Pointer[health.Board]

	mu      sync.Mutex
	private string
	group   string        // empty: no group
	routes  func() Routes // nil: DefaultRoutes
	me      string        // the bot's username, once asked (Me)
}

// HealthKey is Telegram's line on the Sistem page.
const HealthKey = "telegram"

// SetHealth gives the sender a board to report each send to.
func (t *Telegram) SetHealth(b *health.Board) {
	if t != nil {
		t.health.Store(b)
	}
}

// MaxAge is how long a message may wait before it is not worth sending, and
// LateAfter when one that does go out is marked as late.
const (
	MaxAge    = 12 * time.Hour
	LateAfter = 2 * time.Minute
)

// backoff is the wait before attempt n+1: 5s, 10s, 20s … at most 5 minutes.
func backoff(attempts int) time.Duration {
	d := 5 * time.Second
	for i := 1; i < attempts && d < 5*time.Minute; i++ {
		d *= 2
	}
	return min(d, 5*time.Minute)
}

// FromEnv builds a notifier from TRADER_TELEGRAM_TOKEN, TRADER_TELEGRAM_CHAT
// and, optionally, TRADER_TELEGRAM_GROUP. It returns nil, and says so once,
// when the token or the owner's chat is missing: the service runs without
// notices rather than refusing to start.
//
// box keeps the messages until they are sent; nil keeps them in memory.
func FromEnv(ctx context.Context, box Outbox) *Telegram {
	token := strings.TrimSpace(os.Getenv("TRADER_TELEGRAM_TOKEN"))
	chat := strings.TrimSpace(os.Getenv("TRADER_TELEGRAM_CHAT"))
	group := strings.TrimSpace(os.Getenv("TRADER_TELEGRAM_GROUP"))
	if token == "" || chat == "" {
		log.Printf("notify: TRADER_TELEGRAM_TOKEN / TRADER_TELEGRAM_CHAT yok, giriş bildirimi gönderilmeyecek")
		return nil
	}
	t := New(token, chat, group, "https://api.telegram.org")
	if box != nil {
		t.box = box
	}
	go t.run(ctx)
	if group != "" {
		log.Printf("notify: Telegram bildirimi açık (özel sohbet + grup)")
	} else {
		log.Printf("notify: Telegram bildirimi açık (yalnız özel sohbet)")
	}
	return t
}

// New returns a notifier posting to api; group may be empty. Run must be
// started for messages to be delivered; FromEnv does that.
func New(token, private, group, api string) *Telegram {
	return &Telegram{token: token, private: private, group: group, api: strings.TrimRight(api, "/"),
		hc: &http.Client{Timeout: 15 * time.Second}, queue: make(chan message, 256),
		box: &MemOutbox{}, wake: make(chan struct{}, 1), now: time.Now, delay: backoff, tick: 5 * time.Second}
}

// SetRoutes sets where each kind goes. f is asked on every message, so a
// changed setting takes effect with the next one.
func (t *Telegram) SetRoutes(f func() Routes) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.routes = f
	t.mu.Unlock()
}

// HasGroup reports whether a group is set up.
func (t *Telegram) HasGroup() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.group != ""
}

// Send queues text for the chats kind is routed to.
func (t *Telegram) Send(kind, text string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	routes, group := t.routes, t.group
	t.mu.Unlock()
	r, ok := DefaultRoutes()[kind]
	if routes != nil {
		if got, ok2 := routes()[kind]; ok2 {
			r, ok = got, true
		}
	}
	if !ok { // an unknown kind is a bug here, not a reason to stay silent
		r = Route{Private: true}
	}
	if r.Private {
		t.enqueue(message{toPrivate, text})
	}
	if r.Group && group != "" {
		t.enqueue(message{toGroup, text})
	}
}

// Broadcast queues text for every chat, whatever the routes say: it is how a
// test message checks both. It reports whether a group got it too.
func (t *Telegram) Broadcast(text string) (group bool) {
	if t == nil {
		return false
	}
	t.enqueue(message{toPrivate, text})
	if t.HasGroup() {
		t.enqueue(message{toGroup, text})
		return true
	}
	return false
}

// SendTo queues text for one chat, an account's own: it is kept and retried
// like every other message.
func (t *Telegram) SendTo(chat, text string) {
	if t == nil || chat == "" {
		return
	}
	t.enqueue(message{toChat + chat, text})
}

// Sender is a Telegram fixed to one kind of message, for callers that only
// know how to Notify.
type Sender struct {
	t    *Telegram
	kind string
}

// For returns a Sender for kind.
func (t *Telegram) For(kind string) Sender { return Sender{t, kind} }

// Notify sends text as the Sender's kind.
func (s Sender) Notify(text string) { s.t.Send(s.kind, text) }

func (t *Telegram) enqueue(m message) {
	select {
	case t.queue <- m:
	default:
		log.Printf("notify: kuyruk dolu, bildirim atlandı")
	}
}

func (t *Telegram) run(ctx context.Context) {
	tick := time.NewTicker(t.tick)
	defer tick.Stop()
	t.deliver(ctx) // what an earlier run left behind
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-t.queue:
			t.keep(m)
			for more := true; more; { // everything else already handed over
				select {
				case m := <-t.queue:
					t.keep(m)
				default:
					more = false
				}
			}
			t.deliver(ctx)
		case <-tick.C:
			t.deliver(ctx)
		}
	}
}

// keep moves a message from the hand-over queue into the outbox.
func (t *Telegram) keep(m message) {
	if err := t.box.Put(m.to, m.text, t.now()); err != nil {
		log.Printf("notify: bildirim saklanamadı, atlandı (%s): %v", m.to, err)
	}
}

// deliver sends what is due, oldest first. A failure that is Telegram's or
// the network's stops the round (the next message would meet the same wall)
// and puts the message off; one that is the message's own drops it.
func (t *Telegram) deliver(ctx context.Context) {
	now := t.now()
	if now.Before(t.pausedUntil) {
		return
	}
	due, err := t.box.Due(now, 20)
	if err != nil {
		log.Printf("notify: kuyruk okunamadı: %v", err)
		return
	}
	for _, p := range due {
		if ctx.Err() != nil {
			return
		}
		age := now.Sub(p.Created)
		if age > MaxAge {
			log.Printf("notify: %s önceki bildirim gönderilmedi, artık geçerli değil (%s)", age.Round(time.Minute), p.To)
			t.box.Done(p.ID)
			continue
		}
		text := p.Text
		if age > LateAfter {
			text = fmt.Sprintf("⏱ Gecikmeli · %s'de oluştu\n%s", p.Created.In(trTime).Format("15:04"), text)
		}
		err := t.send(ctx, message{p.To, text})
		if err == nil {
			t.box.Done(p.ID)
			t.health.Load().OK(HealthKey, "")
			continue
		}
		// The token is part of the URL; never let it into the log.
		msg := strings.ReplaceAll(err.Error(), t.token, "***")
		var he errHTTP
		if errors.As(err, &he) && he.permanent() {
			log.Printf("notify: gönderilemedi, bırakıldı (%s): %s", p.To, msg)
			t.health.Load().Fail(HealthKey, errors.New(msg))
			t.box.Done(p.ID)
			continue
		}
		t.health.Load().Warn(HealthKey, fmt.Sprintf("yeniden denenecek (%d. deneme): %s", p.Attempts+1, msg))
		wait := t.delay(p.Attempts + 1)
		if he.retryAfter > 0 {
			wait = he.retryAfter
			t.pausedUntil = now.Add(wait)
		}
		log.Printf("notify: gönderilemedi, %s sonra yeniden denenecek (%s, %d. deneme): %s", wait.Round(time.Second), p.To, p.Attempts+1, msg)
		t.box.Later(p.ID, now.Add(wait), p.Attempts+1, msg)
		return
	}
}

// trTime is the time the messages are written in, as everywhere else.
var trTime = time.FixedZone("TRT", 3*3600)

// errHTTP is Telegram's refusal: its status, and how long it asked to wait
// when it was a rate limit.
type errHTTP struct {
	status     int
	retryAfter time.Duration
	body       string
}

func (e errHTTP) Error() string { return fmt.Sprintf("http %d: %s", e.status, e.body) }

// permanent: a refusal sending it again would only repeat — a bad request,
// no such chat, the bot blocked or its token revoked. A rate limit and
// Telegram's own errors pass.
func (e errHTTP) permanent() bool {
	return e.status >= 400 && e.status < 500 && e.status != http.StatusTooManyRequests && e.status != http.StatusRequestTimeout
}

func (t *Telegram) chat(to string) string {
	if id, ok := strings.CutPrefix(to, toChat); ok {
		return id
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if to == toGroup {
		return t.group
	}
	return t.private
}

// errMigrated is a group that became a supergroup: Telegram gives it a new
// id and refuses the old one.
type errMigrated struct{ to int64 }

func (e errMigrated) Error() string { return fmt.Sprintf("grup süper gruba taşındı: %d", e.to) }

func (t *Telegram) send(ctx context.Context, m message) error {
	err := t.post(ctx, t.chat(m.to), m.text)
	var mig errMigrated
	if m.to == toGroup && errors.As(err, &mig) {
		// A group turns into a supergroup on its own (a setting, many members),
		// and the alerts would stop without a word. Follow it for this run and
		// say which id to put in the environment for the next.
		id := strconv.FormatInt(mig.to, 10)
		t.mu.Lock()
		t.group = id
		t.mu.Unlock()
		log.Printf("notify: grup süper gruba taşındı, yeni kimlik %s — TRADER_TELEGRAM_GROUP'u güncelle", id)
		return t.post(ctx, id, m.text)
	}
	return err
}

func (t *Telegram) post(ctx context.Context, chat, text string) error {
	body, _ := json.Marshal(map[string]any{
		"chat_id": chat, "text": text, "disable_web_page_preview": true,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.api+"/bot"+t.token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		var e struct {
			Parameters struct {
				MigrateTo  int64 `json:"migrate_to_chat_id"`
				RetryAfter int   `json:"retry_after"`
			} `json:"parameters"`
		}
		ok := json.Unmarshal(b, &e) == nil
		if ok && e.Parameters.MigrateTo != 0 {
			return errMigrated{e.Parameters.MigrateTo}
		}
		he := errHTTP{status: resp.StatusCode, body: string(b)}
		if resp.StatusCode == http.StatusTooManyRequests {
			he.retryAfter = time.Duration(max(e.Parameters.RetryAfter, 1)) * time.Second
		}
		return he
	}
	return nil
}

// Run delivers queued messages until ctx ends. Exposed for callers that build
// the notifier with New.
func (t *Telegram) Run(ctx context.Context) { t.run(ctx) }
