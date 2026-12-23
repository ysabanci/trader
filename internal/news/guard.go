package news

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// Feed addresses come from the panel, so the collector is a request the
// server makes on a user's behalf to wherever they point it. Left open, that
// reaches what only the server can: the cloud metadata service answers
// unauthenticated on 169.254.169.254 and hands out the instance's private key,
// and everything bound to 127.0.0.1 trusts its caller.
//
// The check that matters runs inside the dialer, on the address actually being
// connected to. Checking the name when the source is added is not enough: DNS
// can answer with a public address then and a private one at poll time, and a
// redirect can point anywhere. Every hop of every redirect dials through here.

// blockedPrefixes are ranges netip has no predicate for. Loopback, private,
// link-local, multicast and unspecified are covered by the methods in blocked.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),     // "this network"; 0.0.0.0 reaches localhost on Linux
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT, used inside cloud networks
	netip.MustParsePrefix("192.0.0.0/24"),  // IETF protocol assignments
	netip.MustParsePrefix("198.18.0.0/15"), // benchmarking
	netip.MustParsePrefix("240.0.0.0/4"),   // reserved, includes broadcast
	netip.MustParsePrefix("64:ff9b::/96"),  // NAT64: embeds an IPv4 address, possibly an internal one
	netip.MustParsePrefix("64:ff9b:1::/48"),
}

// errBlockedAddr is what a refused dial reports.
var errBlockedAddr = errors.New("iç ağ adresine istek atılmaz")

// blocked reports whether ip must not be reached from the collector.
func blocked(ip netip.Addr) bool {
	ip = ip.Unmap() // ::ffff:127.0.0.1 is 127.0.0.1
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// guardControl runs after DNS resolution and before connect, with the literal
// address about to be dialled.
func guardControl(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", errBlockedAddr, address)
	}
	if blocked(ap.Addr()) {
		return fmt.Errorf("%w: %s", errBlockedAddr, ap.Addr())
	}
	return nil
}

// maxRedirects bounds how far a feed may bounce the collector. Real feeds move
// once or twice (http to https, an old path to a new one).
const maxRedirects = 5

// GuardedClient is a client for pages this program did not write: it dials
// no address inside the network, whatever a name or a redirect says.
func GuardedClient(timeout time.Duration) *http.Client { return guardedClient(timeout) }

// guardedClient is the HTTP client for fetching user-supplied feed URLs.
func guardedClient(timeout time.Duration) *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, Control: guardControl}
	tr := &http.Transport{
		// No Proxy: an environment proxy would do the dialling itself, and the
		// check above would only ever see the proxy's address.
		Proxy:                 nil,
		DialContext:           d.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("çok fazla yönlendirme")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("desteklenmeyen yönlendirme şeması %q", req.URL.Scheme)
			}
			return nil
		},
	}
}

// CheckSourceURL rejects a feed address that is not a web address or that
// names an internal host outright. It answers early and with a clear message
// when a source is added; it is not the protection itself — a name that
// resolves inward is only caught at dial time.
func CheckSourceURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return errors.New("adres çözümlenemedi")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("adres http:// veya https:// ile başlamalı")
	}
	host := u.Hostname()
	if host == "" {
		return errors.New("adreste sunucu adı yok")
	}
	if u.User != nil {
		return errors.New("adreste kullanıcı bilgisi olamaz")
	}
	lower := strings.ToLower(strings.TrimSuffix(host, "."))
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") ||
		strings.HasSuffix(lower, ".internal") || strings.HasSuffix(lower, ".local") {
		return errBlockedAddr
	}
	if ip, err := netip.ParseAddr(host); err == nil && blocked(ip) {
		return errBlockedAddr
	}
	return nil
}

// WebURL returns s when it is an absolute http(s) address and "" otherwise.
// Item links come from third-party feeds and end up as href attributes in the
// panel; a javascript: or data: link there would run in the panel's origin.
func WebURL(s string) string {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return s
}
