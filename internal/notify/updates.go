package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Command is a command the bot was sent in a private chat: /start with the
// code that links an account, or /stop.
type Command struct {
	Chat string // the chat's id, where replies and later messages go
	Name string // the sender, as Telegram shows them: @username or first name
	Verb string // "start" or "stop"
	Arg  string // what followed the command: /start's link code
}

// listenWait is how long one getUpdates call waits for a message before it
// answers empty; Telegram allows up to 50 seconds.
const listenWait = 50 * time.Second

// Listen reads what is sent to the bot until ctx ends and hands each /start
// and /stop from a private chat to on; what on returns is the reply, sent to
// that chat. Anything else is answered with a line saying what the bot is for.
//
// The bot is read by long polling, getUpdates, which only one reader per bot
// may do. The service's bot is its own (the A1 watcher on the same server has
// a different one, checked 2026-12-05), and it has no webhook, which would
// refuse getUpdates.
func (t *Telegram) Listen(ctx context.Context, on func(Command) string) {
	if t == nil {
		return
	}
	hc := &http.Client{Timeout: listenWait + 15*time.Second}
	var offset int64
	wait := 5 * time.Second
	for ctx.Err() == nil {
		ups, err := t.updates(ctx, hc, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("notify: bot mesajları okunamadı, %s sonra yeniden: %s", wait, strings.ReplaceAll(err.Error(), t.token, "***"))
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
			if m == nil || m.Chat.Type != "private" {
				continue
			}
			c := Command{Chat: strconv.FormatInt(m.Chat.ID, 10), Name: m.From.display()}
			verb, arg, _ := strings.Cut(strings.TrimSpace(m.Text), " ")
			verb, _, _ = strings.Cut(verb, "@") // /start@SaboxbtBot
			switch verb {
			case "/start", "/stop":
				c.Verb, c.Arg = strings.TrimPrefix(verb, "/"), strings.TrimSpace(arg)
				if reply := on(c); reply != "" {
					t.SendTo(c.Chat, reply)
				}
			default:
				t.SendTo(c.Chat, "Bu bot panelin bildirimlerini gönderir. Bağlamak için panelde Alarmlar → Telegram'ı bağla.")
			}
		}
	}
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
