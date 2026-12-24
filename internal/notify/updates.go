package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Message is a text written to the bot in a private chat.
type Message struct {
	Chat string // the chat's id, where the reply goes
	Name string // the sender, as Telegram shows them: @username or first name
	Text string
	Lang string // the language their Telegram is in ("tr", "en-US"), when it says
}

// Reply is the bot's answer: text, or a PNG with the text as its caption.
type Reply struct {
	Text  string
	Photo []byte
}

// listenWait is how long one getUpdates call waits for a message before it
// answers empty; Telegram allows up to 50 seconds.
const listenWait = 50 * time.Second

// Answering can take a while — a chart is a fetch from the exchange and a
// picture — so each message is handled on its own, a few at a time, and one
// slow answer does not hold up everyone else's.
const (
	handlers      = 4
	handleTimeout = 30 * time.Second
)

// Listen reads what is written to the bot in private chats until ctx ends,
// hands each message to on and sends back what it returns. A group's
// messages are left alone: the service's group only receives.
//
// Replies go straight out, not through the outbox: an answer is about now,
// and a price delivered ten minutes late after a retry would be wrong.
//
// The bot is read by long polling, getUpdates, which only one reader per bot
// may do. The service's bot is its own (the A1 watcher on the same server has
// a different one, checked 2026-12-05), and it has no webhook, which would
// refuse getUpdates.
func (t *Telegram) Listen(ctx context.Context, on func(context.Context, Message) Reply) {
	if t == nil {
		return
	}
	hc := &http.Client{Timeout: listenWait + 15*time.Second}
	slots := make(chan struct{}, handlers)
	var offset int64
	wait := 5 * time.Second
	for ctx.Err() == nil {
		ups, err := t.updates(ctx, hc, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("notify: bot mesajları okunamadı, %s sonra yeniden: %s", wait, t.hide(err))
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min(wait*2, 5*time.Minute)
			continue
		}
		wait = 5 * time.Second
		for _, u := range ups {
			offset = max(offset, u.ID+1)
			m := u.Message
			if m == nil || m.Chat.Type != "private" || strings.TrimSpace(m.Text) == "" {
				continue
			}
			msg := Message{Chat: strconv.FormatInt(m.Chat.ID, 10), Name: m.From.display(), Text: m.Text, Lang: m.From.Lang}
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			go func() {
				defer func() { <-slots }()
				hctx, cancel := context.WithTimeout(ctx, handleTimeout)
				defer cancel()
				r := on(hctx, msg)
				if r.Text == "" && r.Photo == nil {
					return
				}
				if err := t.Answer(hctx, msg.Chat, r); err != nil {
					log.Printf("notify: bot yanıtı gönderilemedi: %s", t.hide(err))
				}
			}()
		}
	}
}

// hide keeps the bot's token out of a logged error: a failed request's URL
// carries it.
func (t *Telegram) hide(err error) string {
	return strings.ReplaceAll(err.Error(), t.token, "***")
}

// Telegram's limits on one message, in characters.
const (
	textLimit    = 4096
	captionLimit = 1024
)

// Answer sends a reply to a chat now, once.
func (t *Telegram) Answer(ctx context.Context, chat string, r Reply) error {
	if r.Photo == nil {
		return t.post(ctx, chat, cut(r.Text, textLimit))
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	w.WriteField("chat_id", chat)
	if r.Text != "" {
		w.WriteField("caption", cut(r.Text, captionLimit))
	}
	part, err := w.CreateFormFile("photo", "grafik.png")
	if err != nil {
		return err
	}
	part.Write(r.Photo)
	if err := w.Close(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.api+"/bot"+t.token+"/sendPhoto", &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := t.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return errHTTP{status: resp.StatusCode, body: string(b)}
	}
	return nil
}

// cut keeps text within one of Telegram's limits.
func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// MenuCommand is one row of the menu Telegram shows by the text box.
type MenuCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// SetMenu publishes the bot's command menu for apps in one language, or with
// code empty for all that have none of their own.
func (t *Telegram) SetMenu(ctx context.Context, cmds []MenuCommand, code string) error {
	if t == nil {
		return nil
	}
	var ok bool
	if err := t.call(ctx, t.hc, "setMyCommands", map[string]any{"commands": cmds, "language_code": code}, &ok); err != nil {
		return errors.New(t.hide(err))
	}
	return nil
}

// IsServiceChat reports whether chat is the service's own private chat, the
// administrator's: their messages are routed there by setting, not by a link.
func (t *Telegram) IsServiceChat(chat string) bool {
	if t == nil || chat == "" {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return chat == t.private
}

type update struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		Text string `json:"text"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		From sender `json:"from"`
	} `json:"message"`
}

type sender struct {
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	Lang      string `json:"language_code"`
}

func (s sender) display() string {
	if s.Username != "" {
		return "@" + s.Username
	}
	return s.FirstName
}

func (t *Telegram) updates(ctx context.Context, hc *http.Client, offset int64) ([]update, error) {
	var out []update
	err := t.call(ctx, hc, "getUpdates", map[string]any{
		"offset": offset, "timeout": int(listenWait / time.Second), "allowed_updates": []string{"message"},
	}, &out)
	return out, err
}

// Me is the bot's username, for the t.me link that opens it; asked once.
func (t *Telegram) Me(ctx context.Context) (string, error) {
	if t == nil {
		return "", fmt.Errorf("telegram kurulu değil")
	}
	t.mu.Lock()
	name := t.me
	t.mu.Unlock()
	if name != "" {
		return name, nil
	}
	var me struct {
		Username string `json:"username"`
	}
	if err := t.call(ctx, t.hc, "getMe", map[string]any{}, &me); err != nil {
		return "", err
	}
	t.mu.Lock()
	t.me = me.Username
	t.mu.Unlock()
	return me.Username, nil
}

// call posts a Bot API method and decodes its result.
func (t *Telegram) call(ctx context.Context, hc *http.Client, method string, args map[string]any, result any) error {
	body, _ := json.Marshal(args)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.api+"/bot"+t.token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return errHTTP{status: resp.StatusCode, body: snippet(b)}
	}
	var env struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(b, &env); err != nil || !env.OK {
		return fmt.Errorf("%s: beklenmeyen yanıt: %s", method, snippet(b))
	}
	return json.Unmarshal(env.Result, result)
}

func snippet(b []byte) string {
	if len(b) > 300 {
		b = b[:300]
	}
	return string(b)
}
