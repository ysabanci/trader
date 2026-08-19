// Package access identifies the person behind a request from the token
// Cloudflare Access puts on it.
//
// The panel has no login of its own and stores no passwords. Access
// authenticates in front of the origin and forwards a signed assertion; this
// package checks that signature and reports the email inside it.
//
// The signature check is the point. The header alone is only trustworthy while
// the origin is unreachable except through Cloudflare — true for a tunnel, and
// false the moment a port is opened or the tunnel is swapped for a plain proxy.
// Verifying means a forged header is rejected in every one of those cases
// instead of quietly becoming an authentication bypass.
package access

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// HeaderName is where Access puts the assertion on every authenticated request.
const HeaderName = "Cf-Access-Jwt-Assertion"

// keyTTL is how long a fetched key set is reused. Cloudflare rotates signing
// keys and publishes the incoming one alongside the outgoing one, so a stale
// set keeps working for a while; an unknown kid also forces a refetch, which is
// what actually covers a rotation.
const keyTTL = 10 * time.Minute

// refetchFloor stops a stream of tokens naming keys that do not exist from
// turning into a stream of requests to Cloudflare.
const refetchFloor = 30 * time.Second

// skew forgives a small clock difference between Cloudflare and this host.
const skew = 60 * time.Second

// Verifier checks Access assertions for one application.
type Verifier struct {
	// TeamDomain is the full Access domain, e.g. "acme.cloudflareaccess.com".
	TeamDomain string
	// AUD is the application's Audience tag, from the Access application's
	// settings. Without it a token minted for a *different* application in the
	// same team would verify here, which is why it is required rather than
	// optional.
	AUD string

	HTTP *http.Client

	mu        sync.RWMutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

// New returns a verifier for one Access application.
func New(teamDomain, aud string) (*Verifier, error) {
	teamDomain = strings.TrimSpace(strings.TrimSuffix(teamDomain, "/"))
	teamDomain = strings.TrimPrefix(strings.TrimPrefix(teamDomain, "https://"), "http://")
	if teamDomain == "" {
		return nil, errors.New("access: takım alan adı boş")
	}
	if strings.TrimSpace(aud) == "" {
		return nil, errors.New("access: AUD etiketi boş — bu olmadan başka bir uygulamanın jetonu da kabul edilirdi")
	}
	return &Verifier{
		TeamDomain: teamDomain,
		AUD:        strings.TrimSpace(aud),
		HTTP:       &http.Client{Timeout: 10 * time.Second},
	}, nil
}

func (v *Verifier) issuer() string { return "https://" + v.TeamDomain }

func (v *Verifier) certsURL() string {
	return "https://" + v.TeamDomain + "/cdn-cgi/access/certs"
}

// Email returns the verified address of whoever Access let through, or an
// error. It never falls back to an unverified value: a caller that cannot tell
// the two apart would defeat the whole exercise.
func (v *Verifier) Email(ctx context.Context, r *http.Request) (string, error) {
	raw := strings.TrimSpace(r.Header.Get(HeaderName))
	if raw == "" {
		return "", errors.New("Access jetonu yok")
	}
	return v.verify(ctx, raw)
}

type claims struct {
	Email string `json:"email"`
	// Cloudflare sends aud as an array; the spec allows a bare string too.
	Aud json.RawMessage `json:"aud"`
	Iss string          `json:"iss"`
	Exp int64           `json:"exp"`
	Nbf int64           `json:"nbf"`
}

func (v *Verifier) verify(ctx context.Context, token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", errors.New("jeton biçimi geçersiz")
	}
	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	hb, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", fmt.Errorf("jeton başlığı çözülemedi: %w", err)
	}
	if err := json.Unmarshal(hb, &head); err != nil {
		return "", fmt.Errorf("jeton başlığı okunamadı: %w", err)
	}
	// Pinned, not read from the token: accepting whatever the token asks for is
	// how "alg: none" and HMAC-with-the-public-key forgeries get in.
	if head.Alg != "RS256" {
		return "", fmt.Errorf("beklenmeyen imza algoritması %q", head.Alg)
	}

	key, err := v.keyFor(ctx, head.Kid)
	if err != nil {
		return "", err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", fmt.Errorf("imza çözülemedi: %w", err)
	}
	signed := token[:len(parts[0])+1+len(parts[1])]
	sum := sha256Sum(signed)
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, sum, sig); err != nil {
		return "", errors.New("imza doğrulanamadı")
	}

	pb, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", fmt.Errorf("jeton gövdesi çözülemedi: %w", err)
	}
	var c claims
	if err := json.Unmarshal(pb, &c); err != nil {
		return "", fmt.Errorf("jeton gövdesi okunamadı: %w", err)
	}

	now := time.Now()
	if c.Exp == 0 || now.After(time.Unix(c.Exp, 0).Add(skew)) {
		return "", errors.New("jetonun süresi dolmuş")
	}
	if c.Nbf != 0 && now.Add(skew).Before(time.Unix(c.Nbf, 0)) {
		return "", errors.New("jeton henüz geçerli değil")
	}
	if c.Iss != v.issuer() {
		return "", fmt.Errorf("beklenmeyen jeton kaynağı %q", c.Iss)
	}
	if !audienceHas(c.Aud, v.AUD) {
		return "", errors.New("jeton bu uygulama için verilmemiş")
	}
	// Trimmed before the emptiness check, not after: an address of nothing but
	// spaces is not an identity, and left alone it would become an account key
	// of its own.
	email := strings.ToLower(strings.TrimSpace(c.Email))
	if email == "" {
		return "", errors.New("jetonda e-posta yok")
	}
	return email, nil
}

// audienceHas accepts both shapes the claim is allowed to take.
func audienceHas(raw json.RawMessage, want string) bool {
	if len(raw) == 0 {
		return false
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		for _, a := range list {
			if a == want {
				return true
			}
		}
		return false
	}
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return one == want
	}
	return false
}

func (v *Verifier) keyFor(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	if kid == "" {
		return nil, errors.New("jetonda anahtar kimliği yok")
	}
	v.mu.RLock()
	k, ok := v.keys[kid]
	fresh := time.Since(v.fetchedAt) < keyTTL
	last := v.fetchedAt
	v.mu.RUnlock()
	if ok && fresh {
		return k, nil
	}
	// An unknown kid is the signal that a rotation happened, so refetch even
	// inside the TTL — but not more often than the floor allows.
	if !ok && time.Since(last) < refetchFloor {
		return nil, fmt.Errorf("bilinmeyen imza anahtarı %q", kid)
	}
	if err := v.refresh(ctx); err != nil {
		return nil, err
	}
	v.mu.RLock()
	k, ok = v.keys[kid]
	v.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("bilinmeyen imza anahtarı %q", kid)
	}
	return k, nil
}

type jwk struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func (v *Verifier) refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.certsURL(), nil)
	if err != nil {
		return err
	}
	hc := v.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("Access anahtarları alınamadı: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Access anahtarları: http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return fmt.Errorf("Access anahtarları çözümlenemedi: %w", err)
	}
	out := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Kty != "RSA" || (k.Alg != "" && k.Alg != "RS256") {
			continue
		}
		pk, err := rsaKey(k)
		if err != nil {
			continue // one unusable key must not discard the rest
		}
		out[k.Kid] = pk
	}
	if len(out) == 0 {
		return errors.New("Access anahtar listesi boş")
	}
	v.mu.Lock()
	v.keys = out
	v.fetchedAt = time.Now()
	v.mu.Unlock()
	return nil
}

func sha256Sum(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func rsaKey(k jwk) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, err
	}
	eb, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return nil, err
	}
	e := new(big.Int).SetBytes(eb)
	if !e.IsInt64() || e.Int64() < 3 {
		return nil, errors.New("geçersiz üs")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(e.Int64())}, nil
}
