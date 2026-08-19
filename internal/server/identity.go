package server

import (
	"context"
	"errors"
	"net/http"
)

// The panel has no login of its own. In front of a deployment Cloudflare Access
// authenticates and signs an assertion onto every request; run locally there is
// no such header and no one to check, so the whole database belongs to one
// configured account instead.
//
// Both cases end at the same place: every request carries an owner, and every
// stored row is filtered by it.

type ctxKey int

const ownerCtxKey ctxKey = iota

// ResolveOwner reports which account a request belongs to. An error refuses the
// request outright — there is no anonymous access to somebody's ledger.
type ResolveOwner func(*http.Request) (string, error)

// SetIdentity installs the resolver. Left unset, the server runs single-user
// and hands everything to fallback.
func (s *Server) SetIdentity(fn ResolveOwner, fallback string) {
	s.identity = fn
	s.soleOwner = fallback
}

func (s *Server) ownerOf(r *http.Request) (string, error) {
	if s.identity == nil {
		if s.soleOwner == "" {
			return "", errors.New("kullanıcı yapılandırılmamış")
		}
		return s.soleOwner, nil
	}
	return s.identity(r)
}

// withOwner resolves the account once, before any handler runs, and refuses the
// request if it cannot. Handlers are then free to assume owner(r) is a real
// account rather than each having to re-check.
func (s *Server) withOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		own, err := s.ownerOf(r)
		if err != nil {
			writeErr(w, http.StatusForbidden, err)
			return
		}
		s.seedOnce(own)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ownerCtxKey, own)))
	})
}

// seedOnce gives an account its starting watchlist the first time it is seen.
// Whoever Access lets in is a real user by definition, so there is no sign-up
// step to hang this off; the first request is it.
//
// The seen set only saves the lookup. seedWatchlist is itself a no-op once the
// account has rows, so a restart that empties the set costs one query, not a
// second seeding.
func (s *Server) seedOnce(owner string) {
	if owner == "" {
		return
	}
	s.seedMu.Lock()
	if s.seeded == nil {
		s.seeded = map[string]bool{}
	}
	done := s.seeded[owner]
	s.seeded[owner] = true
	s.seedMu.Unlock()
	if !done {
		s.seedWatchlist(owner)
	}
}

// owner returns the account withOwner resolved for this request.
func owner(r *http.Request) string {
	v, _ := r.Context().Value(ownerCtxKey).(string)
	return v
}
