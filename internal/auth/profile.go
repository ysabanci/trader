package auth

import (
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

var usernameRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9_.]{1,18})[a-z0-9]$`)

// reservedUsernames cannot be registered: names that read as the service
// itself, so nobody can pose as it to other users.
var reservedUsernames = map[string]bool{
	"admin": true, "administrator": true, "root": true, "system": true, "sistem": true,
	"trader": true, "terminal": true, "destek": true, "support": true, "yonetici": true,
	"yönetici": true, "moderator": true, "mod": true, "owner": true, "sahip": true,
	"api": true, "login": true, "register": true, "null": true, "undefined": true,
}

// CheckUsername: 3–20 characters of lower-case letters, digits, "_" and ".",
// starting and ending with a letter or digit, no "..", not reserved. It is
// checked after lower-casing, so "Ali" and "ali" are the same name.
func CheckUsername(u string) error {
	u = strings.ToLower(strings.TrimSpace(u))
	if !usernameRe.MatchString(u) {
		return errors.New("kullanıcı adı 3–20 karakter olmalı; harf, rakam, _ ve . içerebilir, harf ya da rakamla başlayıp bitmeli")
	}
	if strings.Contains(u, "..") || strings.Contains(u, "._") || strings.Contains(u, "_.") {
		return errors.New("kullanıcı adında noktalar ve alt çizgiler art arda gelemez")
	}
	if reservedUsernames[u] {
		return errors.New("bu kullanıcı adı ayrılmış, başka bir ad seçin")
	}
	return nil
}

// CleanName normalises a first or last name: trimmed, inner runs of spaces
// collapsed. It returns an error unless the result is 2–50 characters of
// letters, with single spaces, hyphens or apostrophes between them.
func CleanName(s, field string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	n := utf8.RuneCountInString(s)
	if n < 2 || n > 50 {
		return "", errors.New(field + " 2–50 karakter olmalı")
	}
	prev := ' '
	for i, r := range s {
		switch {
		case unicode.IsLetter(r):
		case r == ' ' || r == '-' || r == '\'':
			if i == 0 || !unicode.IsLetter(prev) {
				return "", errors.New(field + " yalnız harflerden oluşmalı")
			}
		default:
			return "", errors.New(field + " yalnız harflerden oluşmalı")
		}
		prev = r
	}
	if !unicode.IsLetter(prev) {
		return "", errors.New(field + " yalnız harflerden oluşmalı")
	}
	return s, nil
}

/* ── counting limiter ───────────────────────────────────────────────────── */

// Window allows at most limit events per key per window. It is for things
// that cost us whether or not they succeed — sending an e-mail, storing a
// request — where Throttle, which counts failures, does not apply.
type Window struct {
	limit  int
	window time.Duration

	mu      sync.Mutex
	entries map[string]*windowEntry
}

type windowEntry struct {
	start time.Time
	count int
}

// NewWindow returns a limiter of limit events per window.
func NewWindow(limit int, window time.Duration) *Window {
	return &Window{limit: limit, window: window, entries: map[string]*windowEntry{}}
}

// Allow records an event on key and reports whether it is within the limit.
// A refused event is not counted.
func (w *Window) Allow(key string, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.entries) >= maxEntries {
		for k, e := range w.entries {
			if now.Sub(e.start) >= w.window {
				delete(w.entries, k)
			}
		}
		if len(w.entries) >= maxEntries && w.entries[key] == nil {
			return false // full of live keys: refuse rather than grow
		}
	}
	e := w.entries[key]
	if e == nil || now.Sub(e.start) >= w.window {
		e = &windowEntry{start: now}
		w.entries[key] = e
	}
	if e.count >= w.limit {
		return false
	}
	e.count++
	return true
}
