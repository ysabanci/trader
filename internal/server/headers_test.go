package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// send posts body to target the way a browser tab would, with the given
// Sec-Fetch-Site and Content-Type.
func send(h http.Handler, method, target, body, site, ctype string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = "127.0.0.1:8711" // what nginx sends
	if site != "" {
		r.Header.Set("Sec-Fetch-Site", site)
		r.Header.Set("Origin", "https://trader.yigitsabanci.com")
	}
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const feedBody = `{"name":"Test Kaynak","url":"https://example.com/rss","category":"makro"}`

// TestCrossSitePostRefused is the CSRF case: a foreign page posting to the
// panel while the Access cookie rides along.
func TestCrossSitePostRefused(t *testing.T) {
	h := newServer(t)
	for _, site := range []string{"cross-site", "same-site"} {
		w := send(h, http.MethodPost, "/api/news/sources", feedBody, site, "application/json")
		wantStatus(t, w, http.StatusForbidden)
	}
	w := send(h, http.MethodDelete, "/api/trades/1", "", "cross-site", "")
	wantStatus(t, w, http.StatusForbidden)
}

// TestSameOriginPostAllowed guards against the check locking the panel out of
// its own API — the failure a Host-based comparison would cause behind nginx.
func TestSameOriginPostAllowed(t *testing.T) {
	h := newServer(t)
	w := send(h, http.MethodPost, "/api/news/sources", feedBody, "same-origin", "application/json")
	wantStatus(t, w, http.StatusCreated)
}

// TestCrossSiteReadStillServed: the check is for writes; a cross-site GET is
// ordinary navigation and the browser keeps the response from the other page.
func TestCrossSiteReadStillServed(t *testing.T) {
	h := newServer(t)
	w := send(h, http.MethodGet, "/api/health", "", "cross-site", "")
	wantStatus(t, w, http.StatusOK)
}

// TestPlainTextBodyRefused covers the preflight-free form post: a body that
// parses as JSON but arrives as text/plain.
func TestPlainTextBodyRefused(t *testing.T) {
	h := newServer(t)
	for _, ct := range []string{"text/plain", "application/x-www-form-urlencoded", ""} {
		w := send(h, http.MethodPost, "/api/news/sources", feedBody, "", ct)
		wantStatus(t, w, http.StatusBadRequest)
	}
	w := send(h, http.MethodPost, "/api/news/sources", feedBody, "", "application/json; charset=utf-8")
	wantStatus(t, w, http.StatusCreated)
}

func TestInternalFeedAddressRefused(t *testing.T) {
	h := newServer(t)
	for _, u := range []string{
		"http://169.254.169.254/opc/v1/identity/key.pem",
		"http://127.0.0.1:8711/api/trades",
		"http://localhost/",
	} {
		body := `{"name":"x` + u + `","url":"` + u + `"}`
		w := send(h, http.MethodPost, "/api/news/sources", body, "same-origin", "application/json")
		wantStatus(t, w, http.StatusBadRequest)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := newServer(t)
	for _, p := range []string{"/", "/api/health"} {
		w := send(h, http.MethodGet, p, "", "", "")
		csp := w.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Fatalf("%s: CSP eksik ya da gevşek: %q", p, csp)
		}
		if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
			t.Fatalf("%s: CSP unsafe-* içeriyor: %q", p, csp)
		}
	}
}
