package access

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testAUD = "aud-tag-for-this-app"

// signer stands in for Cloudflare: it serves a JWK set and mints tokens the
// same way, so the tests exercise real RS256 verification rather than a stub.
type signer struct {
	key   *rsa.PrivateKey
	kid   string
	srv   *httptest.Server
	hits  int64 // how many times the key set was fetched
	team  string
	extra *rsa.PrivateKey // a second, unpublished key, for forgery tests
	fail  bool
}

func newSigner(t *testing.T) *signer {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s := &signer{key: k, kid: "kid-1", extra: other}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&s.hits, 1)
		if s.fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if r.URL.Path != "/cdn-cgi/access/certs" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{{
				"kid": s.kid, "kty": "RSA", "alg": "RS256", "use": "sig",
				"n": b64(s.key.N.Bytes()),
				"e": b64([]byte{0x01, 0x00, 0x01}),
			}},
		})
	}))
	t.Cleanup(s.srv.Close)
	s.team = strings.TrimPrefix(s.srv.URL, "http://")
	return s
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// verifier points the package at the fake signer over plain HTTP, which is the
// only reason certsURL is reached through a rewriting transport here.
func (s *signer) verifier(t *testing.T) *Verifier {
	t.Helper()
	v, err := New(s.team, testAUD)
	if err != nil {
		t.Fatal(err)
	}
	v.HTTP = &http.Client{Transport: rewriteToHTTP{}, Timeout: 5 * time.Second}
	return v
}

// rewriteToHTTP sends the verifier's https:// request to the test server.
type rewriteToHTTP struct{}

func (rewriteToHTTP) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme = "http"
	return http.DefaultTransport.RoundTrip(r)
}

type tokenOpts struct {
	email string
	aud   any
	iss   string
	exp   time.Time
	nbf   time.Time
	kid   string
	alg   string
	key   *rsa.PrivateKey
}

func (s *signer) token(t *testing.T, o tokenOpts) string {
	t.Helper()
	if o.email == "" {
		o.email = "yigit@example.com"
	}
	if o.aud == nil {
		o.aud = []string{testAUD}
	}
	if o.iss == "" {
		o.iss = "https://" + s.team
	}
	if o.exp.IsZero() {
		o.exp = time.Now().Add(time.Hour)
	}
	if o.kid == "" {
		o.kid = s.kid
	}
	if o.alg == "" {
		o.alg = "RS256"
	}
	if o.key == nil {
		o.key = s.key
	}
	head, _ := json.Marshal(map[string]string{"alg": o.alg, "kid": o.kid})
	body := map[string]any{"email": o.email, "aud": o.aud, "iss": o.iss, "exp": o.exp.Unix()}
	if !o.nbf.IsZero() {
		body["nbf"] = o.nbf.Unix()
	}
	pay, _ := json.Marshal(body)
	signing := b64(head) + "." + b64(pay)
	sig, err := rsa.SignPKCS1v15(rand.Reader, o.key, crypto.SHA256, sha256Sum(signing))
	if err != nil {
		t.Fatal(err)
	}
	return signing + "." + b64(sig)
}

func req(token string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/watchlist", nil)
	if token != "" {
		r.Header.Set(HeaderName, token)
	}
	return r
}

func TestValidTokenYieldsTheEmail(t *testing.T) {
	s := newSigner(t)
	v := s.verifier(t)
	got, err := v.Email(context.Background(), req(s.token(t, tokenOpts{email: "Yigit@Example.com"})))
	if err != nil {
		t.Fatal(err)
	}
	// Lower-cased so the same person is one account however they typed it.
	if got != "yigit@example.com" {
		t.Fatalf("e-posta: %q", got)
	}
}

// TestForgeryIsRejected is the reason this package exists rather than a header
// read: each case is a token someone could put on a request if they reached
// the origin directly.
func TestForgeryIsRejected(t *testing.T) {
	s := newSigner(t)
	v := s.verifier(t)

	cases := []struct {
		name  string
		token string
	}{
		{"başkasının anahtarıyla imzalanmış", s.token(t, tokenOpts{key: s.extra})},
		{"süresi dolmuş", s.token(t, tokenOpts{exp: time.Now().Add(-2 * time.Hour)})},
		{"henüz geçerli değil", s.token(t, tokenOpts{nbf: time.Now().Add(2 * time.Hour)})},
		{"başka uygulama için", s.token(t, tokenOpts{aud: []string{"another-app"}})},
		{"başka takımdan", s.token(t, tokenOpts{iss: "https://someone-else.cloudflareaccess.com"})},
		{"e-postasız", s.token(t, tokenOpts{email: " "})},
		{"bilinmeyen anahtar", s.token(t, tokenOpts{kid: "kid-yok"})},
		{"biçimsiz", "not.a.jwt"},
		{"boş", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, err := v.Email(context.Background(), req(c.token)); err == nil {
				t.Fatalf("kabul edilmemeliydi, %q döndü", got)
			}
		})
	}
}

// TestTamperedPayloadIsRejected changes the email after signing, which is the
// forgery a signature exists to stop.
func TestTamperedPayloadIsRejected(t *testing.T) {
	s := newSigner(t)
	v := s.verifier(t)
	tok := s.token(t, tokenOpts{email: "yigit@example.com"})
	parts := strings.Split(tok, ".")
	evil, _ := json.Marshal(map[string]any{
		"email": "attacker@example.com", "aud": []string{testAUD},
		"iss": "https://" + s.team, "exp": time.Now().Add(time.Hour).Unix(),
	})
	parts[1] = b64(evil)
	if got, err := v.Email(context.Background(), req(strings.Join(parts, "."))); err == nil {
		t.Fatalf("değiştirilmiş gövde kabul edildi: %q", got)
	}
}

// TestAlgNoneIsRejected covers the classic JWT bypass: strip the signature and
// tell the verifier no algorithm was used.
func TestAlgNoneIsRejected(t *testing.T) {
	s := newSigner(t)
	v := s.verifier(t)
	head, _ := json.Marshal(map[string]string{"alg": "none", "kid": s.kid})
	pay, _ := json.Marshal(map[string]any{
		"email": "attacker@example.com", "aud": []string{testAUD},
		"iss": "https://" + s.team, "exp": time.Now().Add(time.Hour).Unix(),
	})
	if got, err := v.Email(context.Background(), req(b64(head)+"."+b64(pay)+".")); err == nil {
		t.Fatalf("alg:none kabul edildi: %q", got)
	}
}

func TestAudienceMayBeAPlainString(t *testing.T) {
	s := newSigner(t)
	v := s.verifier(t)
	if _, err := v.Email(context.Background(), req(s.token(t, tokenOpts{aud: testAUD}))); err != nil {
		t.Fatalf("tek dizgi aud reddedildi: %v", err)
	}
}

// TestKeysAreCachedAndRefetchedOnRotation checks the two halves of the cache:
// a repeat verification must not go back to Cloudflare, and a key that appears
// after a rotation must be picked up rather than rejected forever.
func TestKeysAreCachedAndRefetchedOnRotation(t *testing.T) {
	s := newSigner(t)
	v := s.verifier(t)

	for i := 0; i < 3; i++ {
		if _, err := v.Email(context.Background(), req(s.token(t, tokenOpts{}))); err != nil {
			t.Fatal(err)
		}
	}
	if got := atomic.LoadInt64(&s.hits); got != 1 {
		t.Fatalf("anahtar seti %d kez çekildi, önbelleğe alınmalıydı", got)
	}

	// Rotate: Cloudflare starts signing with a new kid.
	s.kid = "kid-2"
	v.mu.Lock()
	v.fetchedAt = time.Now().Add(-refetchFloor - time.Second) // floor'u geç
	v.mu.Unlock()
	if _, err := v.Email(context.Background(), req(s.token(t, tokenOpts{}))); err != nil {
		t.Fatalf("rotasyondan sonra doğrulanmalıydı: %v", err)
	}
	if got := atomic.LoadInt64(&s.hits); got != 2 {
		t.Fatalf("rotasyonda tam bir kez yeniden çekilmeliydi, %d", got)
	}
}

// TestUnknownKidDoesNotHammerCloudflare guards the refetch floor.
func TestUnknownKidDoesNotHammerCloudflare(t *testing.T) {
	s := newSigner(t)
	v := s.verifier(t)
	if _, err := v.Email(context.Background(), req(s.token(t, tokenOpts{}))); err != nil {
		t.Fatal(err)
	}
	before := atomic.LoadInt64(&s.hits)
	for i := 0; i < 20; i++ {
		v.Email(context.Background(), req(s.token(t, tokenOpts{kid: "bilinmeyen"})))
	}
	if got := atomic.LoadInt64(&s.hits) - before; got != 0 {
		t.Fatalf("bilinmeyen kid akını %d ek istek üretti", got)
	}
}

func TestNewRequiresTeamAndAUD(t *testing.T) {
	if _, err := New("", "aud"); err == nil {
		t.Fatal("boş takım alan adı kabul edildi")
	}
	if _, err := New("team.cloudflareaccess.com", "  "); err == nil {
		t.Fatal("boş AUD kabul edildi — başka uygulamanın jetonu geçerdi")
	}
}
