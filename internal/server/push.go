package server

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"trader/internal/lang"
	"trader/internal/notify"
	"trader/internal/store"
	"trader/internal/webpush"
)

// Besides Telegram, an account's messages reach the browsers it turned
// notifications on in (Web Push): a phone's home-screen app above all, which
// then hears of an alert with the app closed and no Telegram at all. The
// browser's push service carries them, encrypted to the browser, so the
// service reads none of it.

// pushState is the server's side of Web Push. Nil when it could not start;
// everything here is then a no-op.
type pushState struct {
	sender *webpush.Sender
	key    string // the VAPID public key, base64url: what a page subscribes with
	// slots bounds the sends in flight: a burst of alerts to many browsers
	// waits its turn rather than opening a connection each.
	slots chan struct{}
	wg    sync.WaitGroup // sends in flight; tests wait on it
}

// EnablePush loads the server's VAPID key, making it the first time.
func (s *Server) EnablePush() error {
	der, err := s.store.PushKey(func() ([]byte, error) {
		k, err := webpush.NewKey()
		if err != nil {
			return nil, err
		}
		return k.Marshal()
	})
	if err != nil {
		return err
	}
	k, err := webpush.ParseKey(der)
	if err != nil {
		return err
	}
	s.push = &pushState{
		sender: webpush.NewSender(k),
		key:    base64.RawURLEncoding.EncodeToString(k.Public()),
		slots:  make(chan struct{}, 4),
	}
	return nil
}

func (s *Server) routePush(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/push/subscribe", s.pushSubscribe)
	mux.HandleFunc("POST /api/push/unsubscribe", s.pushUnsubscribe)
	mux.HandleFunc("POST /api/push/here", s.pushHere)
	mux.HandleFunc("POST /api/push/test", s.pushTest)
}

// pushInfo is what the alerts pane needs: whether the server sends, the key
// to subscribe with, and how many of the account's browsers it reaches.
func (s *Server) pushInfo(owner string) map[string]any {
	if s.push == nil {
		return map[string]any{"available": false}
	}
	subs, _ := s.store.PushSubsOf(owner)
	return map[string]any{"available": true, "key": s.push.key, "devices": len(subs)}
}

// pushDevices counts the browsers an account's messages reach.
func (s *Server) pushDevices(owner string) int {
	if s.push == nil {
		return 0
	}
	subs, err := s.store.PushSubsOf(owner)
	if err != nil {
		return 0
	}
	return len(subs)
}

// pushEndpoint is a request naming a browser: the address its push service
// gave it (PushSubscription.endpoint).
type pushEndpoint struct {
	Endpoint string `json:"endpoint"`
}

// pushSubscribe records the browser the request comes from, as
// PushSubscription.toJSON() describes it.
func (s *Server) pushSubscribe(w http.ResponseWriter, r *http.Request) {
	if s.push == nil {
		writeErr(w, http.StatusServiceUnavailable, say("Bildirimler bu sunucuda kapalı"))
		return
	}
	a := authedOf(r)
	if a == nil {
		writeErr(w, http.StatusUnauthorized, say("Önce giriş yapın"))
		return
	}
	var req struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := decode(w, r, &req, 1<<12); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(req.Endpoint) > 2048 || s.push.sender.Vet(req.Endpoint) != nil {
		writeErr(w, http.StatusBadRequest, say("Bu tarayıcının bildirim servisi tanınmıyor"))
		return
	}
	p256dh, err1 := unb64(req.Keys.P256dh)
	auth, err2 := unb64(req.Keys.Auth)
	if err1 != nil || err2 != nil || len(auth) != 16 {
		writeErr(w, http.StatusBadRequest, say("Tarayıcının bildirim anahtarı okunamadı"))
		return
	}
	if _, err := ecdh.P256().NewPublicKey(p256dh); err != nil {
		writeErr(w, http.StatusBadRequest, say("Tarayıcının bildirim anahtarı okunamadı"))
		return
	}
	// The page's origin signs the messages to it when no public address is
	// set (pushSubject). The cross-origin guard has already held it to this
	// host.
	origin := r.Header.Get("Origin")
	if !strings.HasPrefix(origin, "https://") {
		origin = ""
	}
	sub := store.PushSub{Endpoint: req.Endpoint, P256dh: p256dh, Auth: auth, Origin: origin,
		Agent: clip(r.UserAgent(), 200), Created: time.Now()}
	if err := s.store.AddPushSub(owner(r), a.session.Hash, sub); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": s.pushDevices(owner(r))})
}

// pushUnsubscribe forgets one of the account's browsers.
func (s *Server) pushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	var req pushEndpoint
	if err := decode(w, r, &req, 1<<12); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.DeletePushSub(owner(r), req.Endpoint); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": s.pushDevices(owner(r))})
}

// pushHere says whether the browser asking is one the account's messages
// reach, and binds it to the session it asks in, so that signing out of this
// session stops it. A browser may hold a subscription the server has dropped
// (the account signed out of it, or another took it over): the page then
// offers to turn notifications on again rather than claim they are on.
func (s *Server) pushHere(w http.ResponseWriter, r *http.Request) {
	var req pushEndpoint
	if err := decode(w, r, &req, 1<<12); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	a := authedOf(r)
	if a == nil {
		writeErr(w, http.StatusUnauthorized, say("Önce giriş yapın"))
		return
	}
	here, err := s.store.ClaimPushSub(owner(r), req.Endpoint, a.session.Hash)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"here": here})
}

// pushTest sends a notification to the browser asking, and waits for its
// push service's answer: right after turning notifications on, the person
// sees they work — or why not.
func (s *Server) pushTest(w http.ResponseWriter, r *http.Request) {
	var req pushEndpoint
	if err := decode(w, r, &req, 1<<12); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if s.push == nil {
		writeErr(w, http.StatusServiceUnavailable, say("Bildirimler bu sunucuda kapalı"))
		return
	}
	subs, err := s.store.PushSubsOf(owner(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	for _, sub := range subs {
		if sub.Endpoint != req.Endpoint {
			continue
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		m := pushMessage(notify.KindAlert, lang.Load(s.langOf(r)).Say("🔔 Bildirimler açık\nAlarmların bu cihaza da gelecek."))
		m.Payload = withTag(m.Payload, "test")
		switch err := s.pushSend(ctx, sub, m); {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, webpush.ErrGone):
			writeErr(w, http.StatusGone, say("Bu cihazın aboneliği artık geçersiz; bildirimleri yeniden aç"))
		default:
			writeErr(w, http.StatusBadGateway, say("Bildirim servisi şu an kabul etmedi, biraz sonra yeniden deneyin"))
		}
		return
	}
	writeErr(w, http.StatusNotFound, say("Bu cihazda bildirim açık değil"))
}

// pushTell sends a message to every browser of owner, in the background, and
// reports whether there was any.
func (s *Server) pushTell(owner, kind, text string) bool {
	if s.push == nil {
		return false
	}
	subs, err := s.store.PushSubsOf(owner)
	if err != nil {
		log.Printf("push: abonelikler okunamadı: %v", err)
		return false
	}
	if len(subs) == 0 {
		return false
	}
	m := pushMessage(kind, s.sayTo(owner, text))
	p := s.push
	for _, sub := range subs {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			p.slots <- struct{}{}
			defer func() { <-p.slots }()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			s.pushSend(ctx, sub, m)
		}()
	}
	return true
}

// pushSend sends one message and deals with the answer: a subscription its
// push service no longer knows is forgotten; any other failure is logged.
func (s *Server) pushSend(ctx context.Context, sub store.PushSub, m webpush.Message) error {
	err := s.push.sender.Send(ctx, webpush.Subscription{Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth},
		s.pushSubject(sub.Origin), m)
	switch {
	case err == nil:
		s.board.OK(PushHealthKey, "")
	case errors.Is(err, webpush.ErrGone):
		// The service answered: it is the subscription that is gone, which
		// says nothing against the service.
		s.board.OK(PushHealthKey, "")
		if ferr := s.store.ForgetPushEndpoint(sub.Endpoint); ferr != nil {
			log.Printf("push: geçersiz abonelik silinemedi: %v", ferr)
		}
	default:
		// The endpoint's path is the browser's address: a secret, so only
		// the host goes in the log.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		host := ""
		if u, perr := url.Parse(sub.Endpoint); perr == nil {
			host = u.Host
		}
		log.Printf("push: %s: %v", host, err)
		s.board.Warn(PushHealthKey, fmt.Sprintf("%s: %v", host, err))
	}
	return err
}

// pushSubject is who the messages say they come from (RFC 8292's "sub"),
// which Apple's service insists on: the panel's public address, or else the
// address the browser subscribed on.
func (s *Server) pushSubject(origin string) string {
	if strings.HasPrefix(s.publicURL, "https://") {
		return s.publicURL
	}
	return origin
}

// pushMessage turns a Telegram-style message into a notification: its first
// line the title, the rest the text.
func pushMessage(kind, text string) webpush.Message {
	title, body, _ := strings.Cut(strings.TrimSpace(text), "\n")
	title, body = clip(strings.TrimSpace(title), 200), strings.TrimSpace(body)
	m := webpush.Message{TTL: 12 * time.Hour, Urgency: "normal"}
	switch kind {
	case notify.KindAlert, notify.KindSweep:
		// A phone saving power holds back anything less.
		m.Urgency = "high"
	case notify.KindNews, notify.KindICT:
		// A warning ahead of an event, or a pattern on a live chart, is stale
		// within the hour.
		m.TTL = time.Hour
	}
	for limit := 1500; ; limit /= 2 {
		m.Payload = pushJSON(map[string]any{"title": title, "body": clip(body, limit), "kind": kind})
		if len(m.Payload) <= webpush.MaxPayload || limit == 0 {
			return m
		}
	}
}

// withTag gives a notification a tag: a newer one with the same tag
// replaces it on the screen.
func withTag(payload []byte, tag string) []byte {
	var m map[string]any
	if json.Unmarshal(payload, &m) != nil {
		return payload
	}
	m["tag"] = tag
	return pushJSON(m)
}

func pushJSON(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // "<" as itself, not six bytes of the payload
	enc.Encode(v)
	return bytes.TrimSpace(b.Bytes())
}

// clip shortens s to at most n bytes, on a character boundary, marking the
// cut.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n < 4 {
		return ""
	}
	cut := n - len("…")
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// unb64 reads a key as PushSubscription.toJSON() writes it: base64url
// without padding (some browsers pad).
func unb64(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}
