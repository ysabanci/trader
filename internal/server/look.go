package server

import (
	"cmp"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"regexp"
	"time"

	"trader/internal/chartimg"
	"trader/internal/live"
	"trader/internal/store"
)

// The look of the panel — its theme and the choices beside it, the Görünüm page
// — is the account's: chosen on one device, worn on all of them. The browser
// keeps a copy to paint its first page in (web/themeboot.js). What a theme is
// called and how it looks is the page's business; here it is a few short words.

// lookPref is the preference it is kept under.
const lookPref = "look"

// look is what was chosen, by the names the page gives it. Auto, light and dark
// are the system's day and night with a theme for each; an empty choice is the
// theme's own way.
type look struct {
	Theme  string `json:"theme,omitempty"`
	Auto   string `json:"auto,omitempty"`
	Light  string `json:"light,omitempty"`
	Dark   string `json:"dark,omitempty"`
	Rise   string `json:"rise,omitempty"`
	Candle string `json:"candle,omitempty"`
	Motion string `json:"motion,omitempty"`
	// At is when it was chosen, by the server's clock: a page knows by it
	// whether the look it wears is this one.
	At int64 `json:"at"`
}

// lookWord is a choice's name. It goes into the page's attributes as it is.
var lookWord = regexp.MustCompile(`^[a-z0-9-]{0,24}$`)

func (l look) valid() bool {
	for _, w := range []string{l.Theme, l.Auto, l.Light, l.Dark, l.Rise, l.Candle, l.Motion} {
		if !lookWord.MatchString(w) {
			return false
		}
	}
	return true
}

// lookOf is an account's look, nil while it has not chosen one.
func (s *Server) lookOf(own string) *look {
	var l look
	switch err := s.store.Pref(own, lookPref, &l); {
	case err == nil:
		return &l
	case !errors.Is(err, store.ErrNoPref):
		log.Printf("görünüm: %s okunamadı: %v", own, err)
	}
	return nil
}

// chartTheme is the account's look for a chart drawn here, the bot's: its theme
// with its own up and down, hollow candles where it has them. Nil, the default,
// for a chat that speaks for nobody and for an account that has chosen none.
func (s *Server) chartTheme(own string) *chartimg.Theme {
	if own == "" {
		return nil
	}
	l := s.lookOf(own)
	if l == nil {
		return nil
	}
	s.themes.Do(func() {
		if css, err := fs.ReadFile(s.web, "themes.css"); err == nil {
			s.themesRead = chartimg.Themes(css)
		}
	})
	th, ok := s.themesRead[cmp.Or(l.Theme, "grafit")]
	if !ok {
		return nil
	}
	if blue, has := s.themesRead[cmp.Or(l.Theme, "grafit")+"/"+l.Rise]; has {
		th = blue
	}
	th.Hollow = l.Candle == "hollow"
	return &th
}

// saveLook keeps a look for the account and hands it to the account's other
// open pages.
func (s *Server) saveLook(w http.ResponseWriter, r *http.Request) {
	var l look
	if err := decode(w, r, &l, 1<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if !l.valid() {
		writeErr(w, http.StatusBadRequest, errors.New("görünüm ayarı geçersiz"))
		return
	}
	now := time.Now()
	l.At = now.UnixMilli()
	if err := s.store.SetPref(owner(r), lookPref, l, now); err != nil {
		log.Printf("görünüm: yazılamadı: %v", err)
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if s.hub != nil {
		s.hub.Publish(live.Event{Type: "look", Owner: owner(r), Data: l})
	}
	writeJSON(w, http.StatusOK, l)
}
