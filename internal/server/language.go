package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"trader/internal/lang"
	"trader/internal/store"
)

// The panel in the reader's language (package lang). A page is served from one
// of two sets of files, and what the API answers someone reading in English
// goes through the dictionary on its way out. What the server sends on its own
// — an alert, a mail — is in the language the account last used.

// langCookie holds a visitor's choice.
const langCookie = "lang"

// langPref is the preference an account's language is kept under, for what is
// sent to it when no page of its is there to ask.
const langPref = "lang"

// panels is the panel's files in each language. The English ones are made beside
// the start, not before it: a restart keeps nobody waiting for them but who asks
// for English in its first moments.
type panels struct {
	tr   *assetHandler
	en   func() *assetHandler
	lang func(*http.Request) string
}

func newPanels(fsys fs.FS, small bool, of func(*http.Request) string) *panels {
	en := sync.OnceValue(func() *assetHandler { return buildAssets(fsys, small, lang.Load(lang.English)) })
	go en()
	return &panels{tr: buildAssets(fsys, small, nil), en: en, lang: of}
}

// ServeHTTP answers with the reader's file. An address with a version in it
// belongs to the language that has that version: a page and its scripts never
// mix, whatever is chosen in another tab meanwhile.
func (p *panels) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, version := splitVersion(r.URL.Path)
	h := p.tr
	switch {
	case version != "" && p.tr.ver[name] == version:
	case p.lang(r) == lang.English, version != "" && p.en().ver[name] == version:
		h = p.en()
	}
	h.ServeHTTP(w, r)
}

// langOf is the language a request is answered in: that of the page it comes
// from, else the visitor's choice, else the account's, else what the browser
// suggests.
func (s *Server) langOf(r *http.Request) string {
	if l, ok := r.Context().Value(langCtxKey).(string); ok {
		return l
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		page := r.Header.Get("X-Lang")
		if page == "" && r.URL.Path == "/api/live" { // a stream is opened without headers
			page = r.URL.Query().Get("lang")
		}
		if page == lang.Turkish || page == lang.English {
			return page
		}
	}
	if c, err := r.Cookie(langCookie); err == nil && (c.Value == lang.Turkish || c.Value == lang.English) {
		return c.Value
	}
	if a := authedOf(r); a != nil && !isGuest(r) {
		return s.accountLang(a.user.Owner())
	}
	return guessLang(r)
}

// guessLang goes by the browser and by where the visitor is. Turkish is for
// whoever reads it anywhere in their list or is in Turkey, and for a program
// that says nothing, such as the one that fetches a shared link's picture.
func guessLang(r *http.Request) string {
	accept := strings.ToLower(r.Header.Get("Accept-Language"))
	if accept == "" || r.Header.Get("CF-IPCountry") == "TR" {
		return lang.Turkish
	}
	for _, l := range strings.Split(accept, ",") {
		if l = strings.TrimSpace(l); l == "tr" || strings.HasPrefix(l, "tr-") || strings.HasPrefix(l, "tr;") {
			return lang.Turkish
		}
	}
	return lang.English
}

// accountLang is the language an account is written to in. One from before
// there were two reads Turkish.
func (s *Server) accountLang(own string) string {
	if v, ok := s.langs.Load(own); ok {
		return v.(string)
	}
	l := lang.Turkish
	var kept string
	switch err := s.store.Pref(own, langPref, &kept); {
	case err == nil && kept == lang.English:
		l = kept
	case err != nil && !errors.Is(err, store.ErrNoPref):
		return l // the database's trouble: asked again next time
	}
	s.langs.Store(own, l)
	return l
}

func (s *Server) setAccountLang(own, l string) {
	if own == "" || s.accountLang(own) == l {
		return
	}
	if err := s.store.SetPref(own, langPref, l, time.Now()); err == nil {
		s.langs.Store(own, l)
	}
}

// sayTo is a sentence in the language of the account it goes to.
func (s *Server) sayTo(own, text string) string {
	return lang.Load(s.accountLang(own)).Say(text)
}

// pickLanguage takes the choice of a language: ?lang=en on a page, from the
// switch on the pages or from a link that wants to open in it. It is answered in
// that language at once, so that what a shared link shows is right for a program
// that keeps no cookies, and the page takes the word out of its address
// (themeboot.js).
func (s *Server) pickLanguage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.RawQuery != "" && !strings.HasPrefix(r.URL.Path, "/api/") {
			if l := r.URL.Query().Get("lang"); l == lang.Turkish || l == lang.English {
				http.SetCookie(w, &http.Cookie{Name: langCookie, Value: l, Path: "/", MaxAge: 365 * 24 * 3600,
					HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteLaxMode})
				r = r.WithContext(context.WithValue(r.Context(), langCtxKey, l))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// language settles a request's language once its account is known, before a
// handler runs, and has the answer put into it.
func (s *Server) language(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api := strings.HasPrefix(r.URL.Path, "/api/")
		l := s.langOf(r)
		if a := authedOf(r); a != nil && !api && !isGuest(r) {
			s.setAccountLang(a.user.Owner(), l)
		}
		r = r.WithContext(context.WithValue(r.Context(), langCtxKey, l))
		if l != lang.English || !api || untold[r.URL.Path] {
			next.ServeHTTP(w, r)
			return
		}
		t := &tellingWriter{ResponseWriter: w, say: sayFor(r.URL.Path, inSample(r)), bulk: bulk[r.URL.Path]}
		next.ServeHTTP(t, asKept(r))
		t.finish()
	})
}

/* ── what the API says ──────────────────────────────────────────────────── */

// The stream lives too long to be held back, and translates its own (liveText);
// the health check is for a program. The candles are the largest answer there is
// and have no words in them: of those only a refusal is translated.
var (
	untold = map[string]bool{"/api/live": true, "/api/health": true}
	bulk   = map[string]bool{"/api/candles": true, "/api/quote": true}
)

// A field of an answer is one of three things. Most are somebody's own — a note,
// a headline, a drawing's text — or no words at all, and are left alone. Some
// hold a word that is data (lang.Word): kept in Turkish whoever wrote it, read in
// the reader's language, and led back when it returns. And some are sentences the
// server wrote. These two tables name the last two, by the start of the path; the
// entry under "" is for every path.
var (
	dataFields = fields{
		"/api/journal":         "session sessionTag setup account bias overnight rulesOk sample emotion",
		"/api/journal/summary": "key name phase",
		"/api/journal/setups":  "-",
		"/api/book":            "session setup account emotion",
		"/api/backtest":        "name phase",
		"/api/demo":            "name phase next account books starts",
		"/api/prop":            "name phase next",
		"/api/keylevels":       "name",
		"/api/alerts/ict":      "zones",
		"/api/news":            "source",
		"/api/news/sources":    "name",
	}
	saidFields = fields{
		"":                     "error message",
		"/api/meta":            "label desc",
		"/api/demo":            "note text",
		"/api/prop":            "note label detail",
		"/api/journal/summary": "note label detail",
		"/api/backtest":        "note label detail",
		"/api/portfolio":       "warnings",
		"/api/alerts/levels":   "label",
		"/api/ict":             "label",
		"/api/symbols":         "label",
		"/api/resolve":         "label",
		"/api/instrument":      "rateSource warnings",
		"/api/book/import":     "msg settingsError",
		"/api/auth/sessions":   "device",
		"/api/admin":           "*",
	}
)

// fields are names of JSON fields by path, "-" standing for the strings of a
// bare list.
type fields map[string]string

// at is the set for the longest path in the table that p is or lies under.
func (f fields) at(p string) map[string]bool {
	for {
		if names, ok := f[p]; ok {
			set := map[string]bool{}
			for _, n := range strings.Fields(names) {
				set[strings.TrimPrefix(n, "-")] = true
			}
			return set
		}
		i := strings.LastIndexByte(p, '/')
		if i <= 0 {
			return nil
		}
		p = p[:i]
	}
}

// sayFor is how an answer's strings are put into English. The sample account is
// the server's from end to end, so there everything it knows is translated.
func sayFor(path string, sample bool) func(name, value string, key bool) string {
	d, data, said, any := lang.Load(lang.English), dataFields.at(path), saidFields.at(path), saidFields.at("")
	return func(name, value string, key bool) string {
		switch {
		case data[name] && sample:
			return d.Known(value)
		case data[name]:
			return d.Word(value)
		case key:
			return value
		case any[name], said[name], said["*"]:
			return d.Say(value)
		case sample:
			return d.Known(value)
		}
		return value
	}
}

// asKept is a request with its words that are data led back to what they are
// kept as: a trade sent with "Yes" is stored, counted and compared as "Evet".
func asKept(r *http.Request) *http.Request {
	data := dataFields.at(r.URL.Path)
	if data == nil {
		return r
	}
	d := lang.Load(lang.English)
	r = r.Clone(r.Context())
	q, changed := r.URL.Query(), false
	for _, name := range []string{"setup", "name", "sources"} {
		if v := q.Get(name); v != "" {
			words := strings.Split(v, ",")
			for i := range words {
				words[i] = keptAs(name, words[i])
			}
			q.Set(name, strings.Join(words, ","))
			changed = true
		}
	}
	if changed {
		r.URL.RawQuery = q.Encode()
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.Body == nil || kind != "application/json" {
		return r
	}
	const most = 1 << 20 // past any request with words in it; a longer one goes on as it came
	b, err := io.ReadAll(io.LimitReader(r.Body, most+1))
	if err != nil || len(b) > most {
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(b), r.Body), r.Body}
		return r
	}
	b = lang.JSON(b, func(name, value string, key bool) string {
		switch {
		case key:
			return value
		case data[name]:
			return keptAs(name, value)
		case name == "note": // a programme's own note, sent back with a profile made from it
			return d.Unsay(value)
		}
		return value
	})
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(b)), int64(len(b))
	return r
}

// keptAs is what a word that is data, sent in English, is kept as. "Funded" is an
// account of the journal's own in both languages, and a phase only among phases;
// "Breakout" is a firm wherever it is not a setup.
func keptAs(field, value string) string {
	if field == "account" && value == "Funded" || field != "setup" && value == "Breakout" {
		return value
	}
	return lang.Load(lang.English).Unword(value)
}

// liveText puts what a stream's event says into English: an alert that went
// off, an order that filled, a provider's trouble. Quotes and bars, nearly all
// there is, have no words and pass as they are.
func liveText(kind string, frame []byte) []byte {
	switch kind {
	case "alert", "demo", "status", "snapshot":
	default:
		return frame
	}
	d := lang.Load(lang.English)
	return lang.JSON(frame, func(name, value string, key bool) string {
		if key || (name != "text" && name != "detail") {
			return value
		}
		return d.Say(value)
	})
}

// tellingWriter holds a JSON answer back until it is whole and lets its words
// through the dictionary. Anything that is not JSON passes as it comes.
type tellingWriter struct {
	http.ResponseWriter
	say  func(name, value string, key bool) string
	bulk bool // only an error of it is worth holding
	code int
	held *bytes.Buffer
	open bool // the header is out: not JSON
}

func (t *tellingWriter) WriteHeader(code int) {
	if t.open || t.held != nil {
		return
	}
	kind, _, _ := mime.ParseMediaType(t.Header().Get("Content-Type"))
	if kind != "application/json" || (t.bulk && code < http.StatusBadRequest) {
		t.open = true
		t.ResponseWriter.WriteHeader(code)
		return
	}
	t.code, t.held = code, &bytes.Buffer{}
}

func (t *tellingWriter) Write(b []byte) (int, error) {
	if !t.open && t.held == nil {
		t.WriteHeader(http.StatusOK)
	}
	if t.held != nil {
		return t.held.Write(b)
	}
	return t.ResponseWriter.Write(b)
}

func (t *tellingWriter) Unwrap() http.ResponseWriter { return t.ResponseWriter }

func (t *tellingWriter) finish() {
	if t.held == nil {
		return
	}
	b := lang.JSON(t.held.Bytes(), t.say)
	t.Header().Del("Content-Length")
	t.ResponseWriter.WriteHeader(t.code)
	t.ResponseWriter.Write(b)
}
