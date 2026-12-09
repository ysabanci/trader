package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"time"

	"trader/internal/live"
	"trader/internal/notify"
)

// Every account's own messages — its alerts, demo fills, calendar warnings —
// go where it reads them. The administrator's go through the service's
// Telegram settings (their chat, the group). Anyone else's go to a chat they
// linked themselves: before, they went nowhere, and an alert set by anyone
// but the administrator never reached a phone.

// telegramCodeLife is how long a link from "Telegram'ı bağla" stays good.
const telegramCodeLife = 10 * time.Minute

// Tell sends an account's message where it reads it — Telegram, and the
// browsers it turned notifications on in (push.go) — and reports whether it
// went anywhere.
func (s *Server) Tell(owner, kind, text string) bool {
	pushed := s.pushTell(owner, kind, text)
	return s.tellTelegram(owner, kind, text) || pushed
}

// tellTelegram is Tell's Telegram half.
func (s *Server) tellTelegram(owner, kind, text string) bool {
	if s.tg == nil {
		return false
	}
	u, err := s.store.UserByOwner(owner)
	if err != nil {
		return false
	}
	if u.IsAdmin() {
		s.tg.Send(kind, text)
		return true
	}
	l, ok, err := s.store.TelegramLinkOf(owner)
	if err != nil || !ok {
		return false
	}
	s.tg.SendTo(l.Chat, text)
	return true
}

// TelegramReaches reports whether an account's messages reach a phone.
func (s *Server) TelegramReaches(owner string) bool {
	if s.tg == nil {
		return false
	}
	u, err := s.store.UserByOwner(owner)
	if err != nil {
		return false
	}
	if u.IsAdmin() {
		return true
	}
	_, ok, err := s.store.TelegramLinkOf(owner)
	return err == nil && ok
}

// Reaches reports whether an account's messages reach it anywhere but an
// open page: Telegram, or a browser with notifications on.
func (s *Server) Reaches(owner string) bool {
	return s.TelegramReaches(owner) || s.pushDevices(owner) > 0
}

// NotifyOwners lists the accounts Reaches is true for.
func (s *Server) NotifyOwners() []string {
	out := s.TelegramOwners()
	seen := map[string]bool{}
	for _, o := range out {
		seen[o] = true
	}
	if s.push != nil {
		if owners, err := s.store.PushOwners(); err == nil {
			for _, o := range owners {
				if !seen[o] {
					out = append(out, o)
				}
			}
		}
	}
	return out
}

// TelegramOwners lists the accounts whose messages reach Telegram: the
// administrators and every account with a linked chat.
func (s *Server) TelegramOwners() []string {
	if s.tg == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	if users, err := s.store.Users(); err == nil {
		for _, u := range users {
			if u.IsAdmin() {
				seen[u.Owner()] = true
				out = append(out, u.Owner())
			}
		}
	}
	if linked, err := s.store.TelegramLinkedOwners(); err == nil {
		for _, o := range linked {
			if !seen[o] {
				out = append(out, o)
			}
		}
	}
	return out
}

func (s *Server) routeTelegramLink(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/telegram/link", s.telegramLinkGet)
	mux.HandleFunc("POST /api/telegram/link", s.telegramLinkNew)
	mux.HandleFunc("DELETE /api/telegram/link", s.telegramUnlink)
}

// telegramLinkGet says whether the account's messages reach Telegram and how.
func (s *Server) telegramLinkGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.telegramLinkState(r))
}

// telegramLinkState is what the alerts pane shows about Telegram: whether the
// service has a bot, whether the account is the administrator (whose messages
// follow the service's chats) and the chat it linked, if any.
func (s *Server) telegramLinkState(r *http.Request) map[string]any {
	res := map[string]any{"available": s.tg != nil, "admin": false, "linked": false}
	if a := authedOf(r); a != nil && a.user.IsAdmin() {
		res["admin"] = true
	}
	if l, ok, err := s.store.TelegramLinkOf(owner(r)); err == nil && ok {
		res["linked"], res["name"], res["since"] = true, l.Name, l.Linked
	}
	return res
}

// telegramLinkNew hands out a t.me link that opens the bot with a one-time
// code; the bot links the chat it comes back from (BotCommand).
func (s *Server) telegramLinkNew(w http.ResponseWriter, r *http.Request) {
	if s.tg == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("Telegram bu sunucuda kurulu değil"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	bot, err := s.tg.Me(ctx)
	if err != nil || bot == "" {
		log.Printf("telegram: bot adı alınamadı: %v", err)
		writeErr(w, http.StatusBadGateway, say("Telegram'a şu an ulaşılamıyor, biraz sonra yeniden deneyin"))
		return
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	code := base64.RawURLEncoding.EncodeToString(raw)
	expires := time.Now().Add(telegramCodeLife)
	if err := s.store.NewTelegramCode(owner(r), code, expires); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"url": "https://t.me/" + bot + "?start=" + code, "bot": bot, "expires": expires.UTC(),
	})
}

func (s *Server) telegramUnlink(w http.ResponseWriter, r *http.Request) {
	l, ok, err := s.store.TelegramLinkOf(owner(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.store.UnlinkTelegram(owner(r)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if ok && s.tg != nil {
		s.tg.SendTo(l.Chat, "Bu sohbetin panelle bağlantısı kaldırıldı; buraya artık bildirim gelmeyecek.")
	}
	if ok {
		s.publishTelegram(owner(r), false, "")
	}
	w.WriteHeader(http.StatusNoContent)
}

// BotCommand answers what is sent to the bot: /start with a code from
// "Telegram'ı bağla" links the chat to that account, /stop unlinks it.
func (s *Server) BotCommand(c notify.Command) string {
	now := time.Now()
	switch {
	case c.Verb == "start" && c.Arg == "":
		return "Merhaba! Bu bot panelin bildirimlerini gönderir. Bağlamak için panelde Alarmlar → Telegram'ı bağla."
	case c.Verb == "start":
		owner, ok, err := s.store.TakeTelegramCode(c.Arg, now)
		if err != nil {
			log.Printf("telegram: bağlama kodu okunamadı: %v", err)
			return "Şu an bağlanamadı, biraz sonra yeniden deneyin."
		}
		if !ok {
			return "Bu bağlantının süresi dolmuş ya da kullanılmış. Panelde Alarmlar → Telegram'ı bağla'ya yeniden basın."
		}
		if err := s.store.LinkTelegram(owner, c.Chat, c.Name, now); err != nil {
			log.Printf("telegram: %s bağlanamadı: %v", owner, err)
			return "Şu an bağlanamadı, biraz sonra yeniden deneyin."
		}
		log.Printf("telegram: %s bir sohbet bağladı", owner)
		s.publishTelegram(owner, true, c.Name)
		return "✅ Bağlandı. Alarmların, demo işlemlerin ve takvim uyarıların artık buraya gelecek. Ayırmak için /stop yazman yeterli."
	case c.Verb == "stop":
		owners, err := s.store.UnlinkTelegramChat(c.Chat)
		if err != nil {
			log.Printf("telegram: bağlantı kaldırılamadı: %v", err)
			return "Şu an kaldırılamadı, biraz sonra yeniden deneyin."
		}
		for _, o := range owners {
			s.publishTelegram(o, false, "")
		}
		if len(owners) == 0 {
			return "Bu sohbet bir hesaba bağlı değil."
		}
		return "Bağlantı kaldırıldı; bu sohbete artık bildirim gelmeyecek."
	}
	return ""
}

// publishTelegram tells the account's open pages that its chat changed.
func (s *Server) publishTelegram(owner string, linked bool, name string) {
	if s.hub == nil {
		return
	}
	s.hub.Publish(live.Event{Type: "telegram", Owner: owner, Data: map[string]any{"linked": linked, "name": name}})
}

// ListenTelegram reads the bot's commands until ctx ends.
func (s *Server) ListenTelegram(ctx context.Context) {
	if s.tg != nil {
		s.tg.Listen(ctx, s.BotCommand)
	}
}
