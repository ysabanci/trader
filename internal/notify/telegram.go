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
	"time"
)

// Kinds of message. Each goes to the chats its Route names.
const (
	KindAlert    = "alert"    // price, line and zone alerts
	KindSweep    = "sweep"    // ChartGo sweep alerts
	KindICT      = "ict"      // ICT events on a watched symbol: MSS, CISD, SMT, CRT
	KindLiq      = "liq"      // price entering an estimated liquidation zone
	KindNews     = "news"     // economic calendar warnings
	KindDemo     = "demo"     // demo account fills, stops and targets
	KindSecurity = "security" // sign-ins, password changes, sign-up requests
)

// Kinds lists every kind, in the order the settings show them.
var Kinds = []string{KindAlert, KindSweep, KindICT, KindLiq, KindNews, KindDemo, KindSecurity}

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
		KindSecurity: {Private: true},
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

// The two chats a message can go to.
const (
	toPrivate = "private"
	toGroup   = "group"
)

type message struct{ to, text string }

// Telegram posts messages through a bot to the owner's chat and, when one is
// set up, a group.
//
// Sending never blocks the caller: a sign-in must not wait on, or fail
// because of, Telegram. Messages go into a small queue drained by one
// goroutine; if the queue is full the message is dropped and logged. The
// alternative — blocking — would let a flood of failed logins stall real ones.
type Telegram struct {
	token string
	api   string
	hc    *http.Client
	queue chan message

	mu      sync.Mutex
	private string
	group   string        // empty: no group
	routes  func() Routes // nil: DefaultRoutes
}

// FromEnv builds a notifier from TRADER_TELEGRAM_TOKEN, TRADER_TELEGRAM_CHAT
// and, optionally, TRADER_TELEGRAM_GROUP. It returns nil, and says so once,
// when the token or the owner's chat is missing: the service runs without
// notices rather than refusing to start.
func FromEnv(ctx context.Context) *Telegram {
	token := strings.TrimSpace(os.Getenv("TRADER_TELEGRAM_TOKEN"))
	chat := strings.TrimSpace(os.Getenv("TRADER_TELEGRAM_CHAT"))
	group := strings.TrimSpace(os.Getenv("TRADER_TELEGRAM_GROUP"))
	if token == "" || chat == "" {
		log.Printf("notify: TRADER_TELEGRAM_TOKEN / TRADER_TELEGRAM_CHAT yok, giriş bildirimi gönderilmeyecek")
		return nil
	}
	t := New(token, chat, group, "https://api.telegram.org")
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
		hc: &http.Client{Timeout: 15 * time.Second}, queue: make(chan message, 32)}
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
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-t.queue:
			if err := t.send(ctx, m); err != nil {
				// The token is part of the URL; never let it into the log.
				log.Printf("notify: gönderilemedi (%s): %s", m.to, strings.ReplaceAll(err.Error(), t.token, "***"))
			}
		}
	}
}

func (t *Telegram) chat(to string) string {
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
				MigrateTo int64 `json:"migrate_to_chat_id"`
			} `json:"parameters"`
		}
		if json.Unmarshal(b, &e) == nil && e.Parameters.MigrateTo != 0 {
			return errMigrated{e.Parameters.MigrateTo}
		}
		return fmt.Errorf("http %d: %s", resp.StatusCode, b)
	}
	return nil
}

// Run delivers queued messages until ctx ends. Exposed for callers that build
// the notifier with New.
func (t *Telegram) Run(ctx context.Context) { t.run(ctx) }
