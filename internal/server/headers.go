package server

import (
	"net/http"
)

// contentSecurityPolicy limits the panel to its own origin. Every asset is
// embedded in the binary and served from here, so nothing legitimate needs
// another host; an injected script or a link that slipped past WebURL has
// nowhere to load from or send to.
//
// No 'unsafe-inline' for styles: inline style attributes are written through
// CSSOM (el() sets style.cssText), which the policy does not restrict. The one
// <style> element lightweight-charts creates belongs to its attribution logo,
// which is turned off.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self'; " +
	"img-src 'self' data: blob:; " +
	"connect-src 'self'; " +
	"font-src 'self'; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'"

// securityHeaders adds the content policy to every response. nginx sets the
// others (HSTS, nosniff, frame options); the policy lives here so it ships
// with the code it describes and a rebuilt server cannot lose it.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		next.ServeHTTP(w, r)
	})
}

// crossOrigin refuses state-changing requests sent by another site.
//
// The panel has no token of its own: the browser attaches the Cloudflare Access
// cookie to any request for this host, including one a foreign page submits
// as a text/plain form, which needs no preflight. The check reads
// Sec-Fetch-Site, which the browser sets and a page cannot forge. It does not
// rely on comparing Origin with Host, because nginx rewrites Host to 127.0.0.1
// and that comparison would reject the panel's own requests; the fallback is
// only reached by browsers too old to send Sec-Fetch-Site. Requests with
// neither header — curl, the deploy check — are not browser requests and pass.
func crossOrigin(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusForbidden, errCrossOrigin)
	}))
	return cop.Handler(next)
}
