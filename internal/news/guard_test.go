package news

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestBlockedRanges(t *testing.T) {
	cases := map[string]bool{
		"169.254.169.254":      true, // cloud metadata
		"127.0.0.1":            true,
		"::1":                  true,
		"::ffff:127.0.0.1":     true, // mapped form must not slip past
		"10.0.0.5":             true,
		"172.16.3.4":           true,
		"192.168.1.1":          true,
		"100.64.0.1":           true,
		"0.0.0.0":              true,
		"fe80::1":              true,
		"fd00::1":              true,
		"64:ff9b::a9fe:a9fe":   true, // NAT64 wrapping of 169.254.169.254
		"8.8.8.8":              false,
		"104.16.1.1":           false,
		"2606:4700:4700::1111": false,
	}
	for s, want := range cases {
		if got := blocked(netip.MustParseAddr(s)); got != want {
			t.Errorf("blocked(%s) = %v, want %v", s, got, want)
		}
	}
}

// TestGuardedClientRefusesLoopback dials for real: the check has to sit on the
// connection, not on the text of the URL.
func TestGuardedClientRefusesLoopback(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer srv.Close()

	_, err := guardedClient(5 * time.Second).Get(srv.URL)
	if err == nil || !errors.Is(err, errBlockedAddr) {
		t.Fatalf("loopback isteği reddedilmeliydi, hata: %v", err)
	}
	if hit {
		t.Fatal("istek sunucuya ulaştı")
	}
}

// TestCollectorUsesGuardedClient keeps a later refactor from quietly swapping
// the production client for a plain one.
func TestCollectorUsesGuardedClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	c := New(nil)
	_, err := c.fetch(context.Background(), Source{Name: "x", URL: srv.URL})
	if !errors.Is(err, errBlockedAddr) {
		t.Fatalf("collector iç adrese istek atabildi: %v", err)
	}
}

func TestCheckSourceURL(t *testing.T) {
	ok := []string{"https://www.forexlive.com/feed/", "http://example.com/rss", "https://t.me/s/kanal"}
	bad := []string{
		"ftp://example.com/x", "file:///etc/passwd", "javascript:alert(1)",
		"http://169.254.169.254/opc/v1/identity/key.pem", "http://127.0.0.1:8711/api",
		"http://localhost/", "http://[::1]/", "http://metadata.google.internal/",
		"https://user:pw@example.com/", "https:///nohost",
	}
	for _, u := range ok {
		if err := CheckSourceURL(u); err != nil {
			t.Errorf("%s reddedildi: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := CheckSourceURL(u); err == nil {
			t.Errorf("%s kabul edildi", u)
		}
	}
}

func TestParseDropsNonWebLinks(t *testing.T) {
	body := []byte(`<rss><channel>
		<item><title>kötü</title><link>javascript:alert(document.cookie)</link></item>
		<item><title>veri</title><link>data:text/html,&lt;script&gt;1&lt;/script&gt;</link></item>
		<item><title>iyi</title><link>https://example.com/a</link></item>
	</channel></rss>`)
	items, err := parse(body, "test", "https://example.com/rss")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, it := range items {
		got[it.Title] = it.URL
	}
	if got["kötü"] != "" || got["veri"] != "" {
		t.Fatalf("web dışı bağlantı geçti: %q / %q", got["kötü"], got["veri"])
	}
	if got["iyi"] != "https://example.com/a" {
		t.Fatalf("geçerli bağlantı kayboldu: %q", got["iyi"])
	}
}
