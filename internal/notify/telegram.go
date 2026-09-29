// Package notify sends security notices to the owner over Telegram.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// Telegram posts messages through a bot to one chat.
//
// Sending never blocks the caller: a sign-in must not wait on, or fail
// because of, Telegram. Messages go into a small queue drained by one
// goroutine; if the queue is full the message is dropped and logged. The
// alternative — blocking — would let a flood of failed logins stall real ones.
type Telegram struct {
	token string
	chat  string
	api   string
	hc    *http.Client
	queue chan string
}

// FromEnv builds a notifier from TRADER_TELEGRAM_TOKEN and TRADER_TELEGRAM_CHAT.
// It returns nil, and says so once, when either is missing: the service runs
// without notices rather than refusing to start.
func FromEnv(ctx context.Context) *Telegram {
	token := strings.TrimSpace(os.Getenv("TRADER_TELEGRAM_TOKEN"))
	chat := strings.TrimSpace(os.Getenv("TRADER_TELEGRAM_CHAT"))
	if token == "" || chat == "" {
		log.Printf("notify: TRADER_TELEGRAM_TOKEN / TRADER_TELEGRAM_CHAT yok, giriş bildirimi gönderilmeyecek")
		return nil
	}
	t := New(token, chat, "https://api.telegram.org")
	go t.run(ctx)
	log.Printf("notify: Telegram bildirimi açık")
	return t
}

// New returns a notifier posting to api. Run must be started for messages to
// be delivered; FromEnv does that.
func New(token, chat, api string) *Telegram {
	return &Telegram{token: token, chat: chat, api: strings.TrimRight(api, "/"),
		hc: &http.Client{Timeout: 15 * time.Second}, queue: make(chan string, 32)}
}

// Notify queues text for delivery.
func (t *Telegram) Notify(text string) {
	if t == nil {
		return
	}
	select {
	case t.queue <- text:
	default:
		log.Printf("notify: kuyruk dolu, bildirim atlandı")
	}
}

func (t *Telegram) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case text := <-t.queue:
			if err := t.send(ctx, text); err != nil {
				// The token is part of the URL; never let it into the log.
				log.Printf("notify: gönderilemedi: %s", strings.ReplaceAll(err.Error(), t.token, "***"))
			}
		}
	}
}

func (t *Telegram) send(ctx context.Context, text string) error {
	body, _ := json.Marshal(map[string]any{
		"chat_id": t.chat, "text": text, "disable_web_page_preview": true,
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
		return fmt.Errorf("http %d: %s", resp.StatusCode, b)
	}
	return nil
}

// Run delivers queued messages until ctx ends. Exposed for callers that build
// the notifier with New.
func (t *Telegram) Run(ctx context.Context) { t.run(ctx) }
