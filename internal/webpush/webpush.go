// Package webpush sends notifications to browsers through their push
// services, so a phone's home-screen app hears of an alert with the page
// closed. Each message is encrypted to the browser's own key (RFC 8291,
// aes128gcm) and the request is signed with the server's VAPID key
// (RFC 8292), the key the browser subscribed with.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Subscription is where one browser asked to be reached: the push service's
// address for it and the keys its messages are encrypted to.
type Subscription struct {
	Endpoint string
	P256dh   []byte // the browser's public key, an uncompressed P-256 point
	Auth     []byte // the browser's authentication secret
}

// Key is the server's VAPID key. A browser subscribes with its public half,
// and its push service then takes only requests signed with the private half:
// a new key would orphan every subscription, so it is made once and kept.
type Key struct{ priv *ecdsa.PrivateKey }

// NewKey makes a key.
func NewKey() (*Key, error) {
	p, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Key{p}, nil
}

// ParseKey reads a key Marshal wrote.
func ParseKey(der []byte) (*Key, error) {
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	p, ok := k.(*ecdsa.PrivateKey)
	if !ok || p.Curve != elliptic.P256() {
		return nil, errors.New("webpush: not a P-256 key")
	}
	return &Key{p}, nil
}

// Marshal writes the key for storage (PKCS #8).
func (k *Key) Marshal() ([]byte, error) { return x509.MarshalPKCS8PrivateKey(k.priv) }

// Public is the key browsers subscribe with (applicationServerKey): the
// uncompressed point.
func (k *Key) Public() []byte {
	pub, err := k.priv.PublicKey.ECDH()
	if err != nil {
		return nil
	}
	return pub.Bytes()
}

var b64 = base64.RawURLEncoding

// authorization signs a request to endpoint (RFC 8292): a JWT naming the
// push service's origin, an expiry within the day the services allow, and
// who runs the server — an https address or a mailto: one, left out when
// there is none (a local run).
func (k *Key) authorization(endpoint, subject string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	c := map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix()}
	if subject != "" {
		c["sub"] = subject
	}
	claims, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	signing := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, sum[:])
	if err != nil {
		return "", err
	}
	// ES256 is r and s side by side, 32 bytes each — not ASN.1.
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return "vapid t=" + signing + "." + b64.EncodeToString(sig) + ", k=" + b64.EncodeToString(k.Public()), nil
}

// recordSize is the aes128gcm record size: a message is one record, so it
// caps the message too.
const recordSize = 4096

// MaxPayload is the most a message may carry. Push services take 4 KB
// bodies; the header (86 bytes), the padding delimiter and the tag fit around
// this with room to spare.
const MaxPayload = 3800

// ErrTooLarge is a payload over MaxPayload.
var ErrTooLarge = errors.New("webpush: payload too large")

// encrypt seals plaintext for sub as one aes128gcm record (RFC 8291 §3.4,
// RFC 8188). The salt and the one-off sender key are arguments so the RFC's
// example can be reproduced; Send draws both afresh for every message.
func encrypt(plaintext []byte, sub Subscription, salt []byte, sender *ecdh.PrivateKey) ([]byte, error) {
	if len(plaintext) > MaxPayload {
		return nil, ErrTooLarge
	}
	if len(sub.Auth) != 16 {
		return nil, errors.New("webpush: the browser's auth secret is not 16 bytes")
	}
	browser, err := ecdh.P256().NewPublicKey(sub.P256dh)
	if err != nil {
		return nil, fmt.Errorf("webpush: the browser's key: %w", err)
	}
	shared, err := sender.ECDH(browser)
	if err != nil {
		return nil, err
	}
	senderPub := sender.PublicKey().Bytes()
	keyInfo := "WebPush: info\x00" + string(sub.P256dh) + string(senderPub)
	ikm, err := hkdf.Key(sha256.New, shared, sub.Auth, keyInfo, 32)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// Header: salt, record size, the sender key's length and the key itself.
	out := make([]byte, 0, 16+4+1+len(senderPub)+len(plaintext)+1+gcm.Overhead())
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, byte(len(senderPub)))
	out = append(out, senderPub...)
	// The last (and only) record ends with the delimiter 0x02.
	padded := make([]byte, len(plaintext)+1)
	copy(padded, plaintext)
	padded[len(plaintext)] = 2
	return gcm.Seal(out, nonce, padded, nil), nil
}

// pushHosts are the push services browsers subscribe through. Endpoints come
// from the browser, so from anyone signed in; taking any address would let a
// subscription aim the server's requests wherever it liked.
var pushHosts = []string{
	"fcm.googleapis.com",        // Chrome, Android browsers, Opera, Samsung Internet
	"push.services.mozilla.com", // Firefox
	"push.apple.com",            // Safari and iPhone home-screen apps
	"notify.windows.com",        // Edge on Windows
}

// Allowed reports whether endpoint is an https address of a known push
// service.
func Allowed(endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return errors.New("webpush: not an https push address")
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range pushHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return nil
		}
	}
	return fmt.Errorf("webpush: %s is not a known push service", host)
}

// ErrGone means the push service no longer knows the subscription — the
// browser unsubscribed, or the app was removed — and it should be forgotten.
var ErrGone = errors.New("webpush: subscription gone")

// Message is one notification on its way.
type Message struct {
	Payload []byte        // what the service worker reads
	TTL     time.Duration // how long the service may hold it for a device that is off
	Urgency string        // very-low, low, normal or high: a phone saving power waits for high
}

// Sender posts messages to push services.
type Sender struct {
	Key    *Key
	Client *http.Client
	// Allow vets an endpoint before anything goes to it; nil means Allowed.
	// Tests let their own server through.
	Allow func(endpoint string) error
}

// Vet reports whether the sender would post to endpoint.
func (s *Sender) Vet(endpoint string) error {
	if s.Allow != nil {
		return s.Allow(endpoint)
	}
	return Allowed(endpoint)
}

// NewSender sends with key.
func NewSender(key *Key) *Sender {
	return &Sender{Key: key, Client: &http.Client{
		Timeout: 15 * time.Second,
		// A push service answers; it does not send the request elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Send encrypts m to sub and posts it, signed as subject (the server's https
// address). ErrGone tells the caller to drop the subscription.
func (s *Sender) Send(ctx context.Context, sub Subscription, subject string, m Message) error {
	if err := s.Vet(sub.Endpoint); err != nil {
		return err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	sender, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	body, err := encrypt(m.Payload, sub, salt, sender)
	if err != nil {
		return err
	}
	auth, err := s.Key.authorization(sub.Endpoint, subject, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", strconv.Itoa(int(m.TTL/time.Second)))
	if m.Urgency != "" {
		req.Header.Set("Urgency", m.Urgency)
	}
	req.Header.Set("Authorization", auth)
	resp, err := s.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrGone
	default:
		return fmt.Errorf("webpush: %s: HTTP %d %s", req.URL.Host, resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
}
