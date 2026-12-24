// Package mail sends the two e-mails the service ever sends: the account
// activation link after an admin approves a sign-up, and the password reset
// link.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"trader/internal/health"
	"trader/internal/lang"
)

// Message is one e-mail.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

// Sender delivers a message.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

/* ── Resend ─────────────────────────────────────────────────────────────── */

// Resend sends through resend.com's HTTP API. HTTP rather than SMTP because
// Oracle blocks outbound port 25 on this host, and an API key scoped to
// sending is a smaller thing to hold than a mailbox password.
type Resend struct {
	key, from, api string
	hc             *http.Client
}

// NewResend returns a sender. api is the base URL; tests point it elsewhere.
func NewResend(key, from, api string) *Resend {
	return &Resend{key: key, from: from, api: strings.TrimRight(api, "/"), hc: &http.Client{Timeout: 15 * time.Second}}
}

func (r *Resend) Send(ctx context.Context, m Message) error {
	body, _ := json.Marshal(map[string]any{
		"from": r.from, "to": []string{m.To}, "subject": m.Subject, "text": m.Text, "html": m.HTML,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.api+"/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("resend http %d: %s", resp.StatusCode, b)
	}
	return nil
}

/* ── development sender ─────────────────────────────────────────────────── */

// Logger writes messages to the log instead of sending them: a local run
// needs no mail account, and the links can be copied from the terminal.
type Logger struct{}

func (Logger) Send(_ context.Context, m Message) error {
	log.Printf("mail (gönderilmedi, geliştirme kipi) → %s: %s\n%s", m.To, m.Subject, m.Text)
	return nil
}

/* ── queue ──────────────────────────────────────────────────────────────── */

// DailyCap bounds how many e-mails go out per UTC day. Sign-up and password
// reset can be started by anyone, so without a ceiling a script could spend
// the provider's allowance (Resend's free tier: 100 a day) — or use the form
// to mail strangers — until real messages stop getting through. The ceiling
// sits under the allowance so the provider never starts refusing us.
const DailyCap = 80

// Queue sends in the background. The request that triggers a message never
// waits for it, which also means a response cannot be timed to learn whether
// a message was sent at all.
type Queue struct {
	sender Sender
	ch     chan Message
	cap    int

	mu   sync.Mutex
	day  string
	sent int

	// health is told how each message went (SetHealth); the day's limit
	// reached is a warning. Atomic: the queue is already running when it is
	// given.
	health atomic.Pointer[health.Board]
}

// SetHealth gives the queue a board to report each message to.
func (q *Queue) SetHealth(b *health.Board) {
	q.health.Store(b)
}

// HealthKey is mail's line on the Sistem page.
const HealthKey = "mail"

// NewQueue returns a queue over sender with the given daily ceiling.
func NewQueue(sender Sender, dailyCap int) *Queue {
	return &Queue{sender: sender, ch: make(chan Message, 64), cap: dailyCap}
}

// ErrCapReached is returned when today's ceiling has been used up.
var ErrCapReached = errors.New("günlük e-posta sınırına ulaşıldı")

// Enqueue queues m. It fails, without blocking, when the day's ceiling is
// reached or the queue is full.
func (q *Queue) Enqueue(m Message) error {
	q.mu.Lock()
	today := time.Now().UTC().Format("2006-01-02")
	if q.day != today {
		q.day, q.sent = today, 0
	}
	if q.sent >= q.cap {
		q.mu.Unlock()
		log.Printf("mail: günlük sınır (%d) doldu, %q atlandı", q.cap, m.Subject)
		q.health.Load().Warn(HealthKey, fmt.Sprintf("günlük sınır (%d) doldu", q.cap))
		return ErrCapReached
	}
	q.sent++
	q.mu.Unlock()
	select {
	case q.ch <- m:
		return nil
	default:
		log.Printf("mail: kuyruk dolu, %q atlandı", m.Subject)
		return errors.New("e-posta kuyruğu dolu")
	}
}

// Run delivers queued messages until ctx ends.
func (q *Queue) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-q.ch:
			sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			if err := q.sender.Send(sctx, m); err != nil {
				log.Printf("mail: %s adresine gönderilemedi: %v", m.To, err)
				q.health.Load().Fail(HealthKey, err)
			} else {
				q.health.Load().OK(HealthKey, "")
			}
			cancel()
		}
	}
}

// Config is what the service needs to send mail.
type Config struct {
	Queue *Queue
	// PublicURL is the address links point at. It comes from configuration,
	// never from the request: a Host header chosen by whoever asks for a reset
	// would otherwise decide where the reset link in the victim's inbox leads.
	PublicURL string
}

// FromEnv reads TRADER_RESEND_KEY, TRADER_MAIL_FROM and TRADER_PUBLIC_URL.
//
// With no key the queue is nil — approving a sign-up then fails with a clear
// message — unless TRADER_MAIL_LOG=1 asks for messages to be written to the
// log instead, which is for local runs. Falling back to the log silently
// would make an approval look successful while the activation link went
// nowhere but the server's journal.
func FromEnv(ctx context.Context, fallbackURL string) Config {
	key := strings.TrimSpace(os.Getenv("TRADER_RESEND_KEY"))
	from := strings.TrimSpace(os.Getenv("TRADER_MAIL_FROM"))
	public := strings.TrimRight(strings.TrimSpace(os.Getenv("TRADER_PUBLIC_URL")), "/")
	if public == "" {
		public = fallbackURL
	}
	var sender Sender
	switch {
	case key != "" && from != "":
		sender = NewResend(key, from, "https://api.resend.com")
		log.Printf("mail: Resend ile gönderiliyor (%s), bağlantılar %s", from, public)
	case os.Getenv("TRADER_MAIL_LOG") == "1":
		sender = Logger{}
		log.Printf("mail: geliştirme kipi — e-postalar gönderilmeyecek, loga yazılacak")
	default:
		log.Printf("mail: TRADER_RESEND_KEY / TRADER_MAIL_FROM yok — e-posta KAPALI: kayıt onayı ve şifre sıfırlama çalışmaz")
		return Config{PublicURL: public}
	}
	q := NewQueue(sender, DailyCap)
	go q.Run(ctx)
	return Config{Queue: q, PublicURL: public}
}

/* ── the two messages ───────────────────────────────────────────────────── */

var page = template.Must(template.New("mail").Parse(`<!doctype html>
<html lang="{{.Lang}}"><body style="font-family:-apple-system,Segoe UI,Roboto,sans-serif;color:#1f2733;line-height:1.5">
<p>{{.Hello}}</p>
<p>{{.Lead}}</p>
<p><a href="{{.Link}}" style="display:inline-block;background:#1f6feb;color:#fff;padding:10px 16px;border-radius:6px;text-decoration:none">{{.Button}}</a></p>
<p style="color:#6b7686;font-size:13px">{{.Valid}} {{.Paste}}<br>{{.Link}}</p>
<p style="color:#6b7686;font-size:13px">{{.Ignore}}</p>
</body></html>`))

type content struct{ Lang, Subject, Hello, Lead, Button, Link, Valid, Paste, Ignore string }

// write makes a message in the reader's language.
func write(code, to, name string, c content) Message {
	if code == "" {
		code = lang.Turkish // a request from before there were two
	}
	d := lang.Load(code)
	c.Lang, c.Hello = code, d.Say("Merhaba")+" "+name+","
	for _, s := range []*string{&c.Subject, &c.Lead, &c.Button, &c.Valid, &c.Ignore} {
		*s = d.Say(*s)
	}
	c.Paste = d.Say("Düğme çalışmazsa bu adresi tarayıcına yapıştır:")
	var b bytes.Buffer
	page.Execute(&b, c) // html/template escapes the name: it is whatever the applicant typed
	text := fmt.Sprintf("%s\n\n%s\n\n%s:\n%s\n\n%s\n\n%s\n", c.Hello, c.Lead, c.Button, c.Link, c.Valid, c.Ignore)
	return Message{To: to, Subject: c.Subject, Text: text, HTML: b.String()}
}

// Activation is the mail sent once an admin approves a sign-up, in the language
// the request was made in.
func Activation(code, to, name, link string) Message {
	return write(code, to, name, content{
		Subject: "Terminal hesabın onaylandı",
		Lead:    "Terminal başvurun onaylandı. Hesabını kullanmaya başlamak için etkinleştir.",
		Button:  "Hesabımı etkinleştir", Link: link,
		Valid:  "Bağlantı 7 gün geçerli ve tek kullanımlık.",
		Ignore: "Bu başvuruyu sen yapmadıysan bu e-postayı yok say; bağlantı kullanılmazsa hesap açılmaz.",
	})
}

// PasswordReset is the mail sent for "forgot password".
func PasswordReset(code, to, name, link string) Message {
	return write(code, to, name, content{
		Subject: "Terminal şifre sıfırlama",
		Lead:    "Terminal hesabın için şifre sıfırlama istendi.",
		Button:  "Yeni şifre belirle", Link: link,
		Valid:  "Bağlantı 30 dakika geçerli ve tek kullanımlık.",
		Ignore: "Bunu sen istemediysen bu e-postayı yok say; şifren değişmez.",
	})
}
