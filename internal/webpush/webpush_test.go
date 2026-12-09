package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func unb64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := b64.DecodeString(strings.Join(strings.Fields(s), ""))
	if err != nil {
		t.Fatalf("base64 %q: %v", s, err)
	}
	return b
}

// The example of RFC 8291 §5, with Appendix A's inputs: the same keys and
// salt must give the same 145 bytes, or no browser could read us.
func TestEncryptMatchesRFC8291Example(t *testing.T) {
	sender, err := ecdh.P256().NewPrivateKey(unb64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	sub := Subscription{
		P256dh: unb64(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcx aOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		Auth:   unb64(t, "BTBZMqHH6r4Tts7J_aSIgg"),
	}
	got, err := encrypt([]byte("When I grow up, I want to be a watermelon"), sub, unb64(t, "DGv6ra1nlYgDCS1FRnbzlw"), sender)
	if err != nil {
		t.Fatal(err)
	}
	want := unb64(t, `DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27ml
		mlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPT
		pK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN`)
	if !bytes.Equal(got, want) {
		t.Fatalf("encrypt:\n got %s\nwant %s", b64.EncodeToString(got), b64.EncodeToString(want))
	}
}

// browser is the receiving end, as a user agent holds it.
type browser struct {
	priv *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) browser {
	t.Helper()
	p, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)
	return browser{p, auth}
}

func (b browser) sub(endpoint string) Subscription {
	return Subscription{Endpoint: endpoint, P256dh: b.priv.PublicKey().Bytes(), Auth: b.auth}
}

// open decrypts a message the way a browser does (RFC 8291 §3.4 from the
// receiving side), checking the header as it goes.
func (b browser) open(t *testing.T, body []byte) []byte {
	t.Helper()
	if len(body) < 21 {
		t.Fatalf("body of %d bytes", len(body))
	}
	salt, rs, idlen := body[:16], binary.BigEndian.Uint32(body[16:20]), int(body[20])
	if rs != recordSize || idlen != 65 {
		t.Fatalf("header: rs %d idlen %d", rs, idlen)
	}
	senderPub, err := ecdh.P256().NewPublicKey(body[21 : 21+idlen])
	if err != nil {
		t.Fatal(err)
	}
	shared, err := b.priv.ECDH(senderPub)
	if err != nil {
		t.Fatal(err)
	}
	info := "WebPush: info\x00" + string(b.priv.PublicKey().Bytes()) + string(senderPub.Bytes())
	ikm, _ := hkdf.Key(sha256.New, shared, b.auth, info, 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if len(plain) == 0 || plain[len(plain)-1] != 2 {
		t.Fatalf("no last-record delimiter: % x", plain)
	}
	return plain[:len(plain)-1]
}

func TestEncryptOpensForTheBrowserOnly(t *testing.T) {
	b, other := newBrowser(t), newBrowser(t)
	sender, _ := ecdh.P256().GenerateKey(rand.Reader)
	salt := make([]byte, 16)
	rand.Read(salt)
	msg := []byte(`{"title":"BTCUSDT 43.500 üstünde"}`)
	body, err := encrypt(msg, b.sub(""), salt, sender)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.open(t, body); !bytes.Equal(got, msg) {
		t.Fatalf("opened %q, want %q", got, msg)
	}
	// Another browser's keys must not read it.
	shared, _ := other.priv.ECDH(sender.PublicKey())
	info := "WebPush: info\x00" + string(other.priv.PublicKey().Bytes()) + string(sender.PublicKey().Bytes())
	ikm, _ := hkdf.Key(sha256.New, shared, other.auth, info, 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	if _, err := gcm.Open(nil, nonce, body[86:], nil); err == nil {
		t.Fatal("another browser opened the message")
	}
	if _, err := encrypt(make([]byte, MaxPayload+1), b.sub(""), salt, sender); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized payload: %v", err)
	}
}

// The VAPID header is a JWT a push service can verify with the key the
// browser subscribed with: ES256 over the push service's origin, an expiry
// within a day, and the server's address.
func TestAuthorizationIsAVerifiableJWT(t *testing.T) {
	k, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	h, err := k.authorization("https://fcm.googleapis.com/fcm/send/abc", "https://trader.example.com", now)
	if err != nil {
		t.Fatal(err)
	}
	t1, k1, ok := strings.Cut(strings.TrimPrefix(h, "vapid t="), ", k=")
	if !ok || !strings.HasPrefix(h, "vapid t=") {
		t.Fatalf("header %q", h)
	}
	if !bytes.Equal(unb64(t, k1), k.Public()) || len(k.Public()) != 65 || k.Public()[0] != 4 {
		t.Fatal("k is not the uncompressed public key")
	}
	parts := strings.Split(t1, ".")
	if len(parts) != 3 {
		t.Fatalf("jwt %q", t1)
	}
	var head, claims map[string]any
	json.Unmarshal(unb64(t, parts[0]), &head)
	json.Unmarshal(unb64(t, parts[1]), &claims)
	if head["alg"] != "ES256" || claims["aud"] != "https://fcm.googleapis.com" || claims["sub"] != "https://trader.example.com" {
		t.Fatalf("head %v claims %v", head, claims)
	}
	if exp := int64(claims["exp"].(float64)); exp <= now.Unix() || exp > now.Add(24*time.Hour).Unix() {
		t.Fatalf("exp %d not within a day", exp)
	}
	sig := unb64(t, parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	if len(sig) != 64 || !ecdsa.Verify(&k.priv.PublicKey, sum[:], r, s) {
		t.Fatal("signature does not verify")
	}
}

func TestKeySurvivesStorage(t *testing.T) {
	k, _ := NewKey()
	der, err := k.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseKey(der)
	if err != nil || !bytes.Equal(back.Public(), k.Public()) {
		t.Fatalf("parse: %v", err)
	}
	if _, err := ParseKey([]byte("not a key")); err == nil {
		t.Fatal("parsed garbage")
	}
}

func TestOnlyKnownPushServicesAreAllowed(t *testing.T) {
	for _, ok := range []string{
		"https://fcm.googleapis.com/fcm/send/abc:def",
		"https://updates.push.services.mozilla.com/wpush/v2/gAAA",
		"https://web.push.apple.com/QGuQyavXut",
		"https://wns2-par02p.notify.windows.com/w/?token=BQYAAA",
		"https://fcm.googleapis.com:443/fcm/send/x",
	} {
		if err := Allowed(ok); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"http://fcm.googleapis.com/fcm/send/abc",
		"https://fcm.googleapis.com.evil.example/x",
		"https://evilfcm.googleapis.com.example/x",
		"https://127.0.0.1/x",
		"https://localhost/x",
		"https://fcm.googleapis.com:8443/x",
		"https://user@fcm.googleapis.com/x",
		"https://example.com/push.apple.com",
		"not a url",
		"",
	} {
		if err := Allowed(bad); err == nil {
			t.Errorf("%s allowed", bad)
		}
	}
}

// A message goes out as RFC 8291 and 8292 ask, and the push service's
// answer is read: 201 delivered, 404 and 410 gone, anything else an error.
func TestSendPostsAnEncryptedSignedMessage(t *testing.T) {
	var got *http.Request
	var body []byte
	status := http.StatusCreated
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
	}))
	defer srv.Close()
	k, _ := NewKey()
	s := NewSender(k)
	s.Client = srv.Client()
	s.Allow = func(string) error { return nil }
	b := newBrowser(t)
	msg := Message{Payload: []byte(`{"title":"x"}`), TTL: time.Hour, Urgency: "high"}
	if err := s.Send(context.Background(), b.sub(srv.URL+"/push/1"), "https://trader.example.com", msg); err != nil {
		t.Fatal(err)
	}
	if got.Method != http.MethodPost || got.URL.Path != "/push/1" ||
		got.Header.Get("Content-Encoding") != "aes128gcm" || got.Header.Get("TTL") != "3600" ||
		got.Header.Get("Urgency") != "high" || !strings.HasPrefix(got.Header.Get("Authorization"), "vapid t=") {
		t.Fatalf("request %s %s %v", got.Method, got.URL, got.Header)
	}
	if plain := b.open(t, body); string(plain) != `{"title":"x"}` {
		t.Fatalf("payload %q", plain)
	}
	for code, gone := range map[int]bool{http.StatusGone: true, http.StatusNotFound: true, http.StatusInternalServerError: false, http.StatusTooManyRequests: false} {
		status = code
		err := s.Send(context.Background(), b.sub(srv.URL+"/push/1"), "https://trader.example.com", msg)
		if err == nil || errors.Is(err, ErrGone) != gone {
			t.Errorf("HTTP %d: %v", code, err)
		}
	}
}

func TestSendRefusesAnAddressOutsideThePushServices(t *testing.T) {
	hit := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer srv.Close()
	k, _ := NewKey()
	s := NewSender(k)
	s.Client = srv.Client()
	err := s.Send(context.Background(), newBrowser(t).sub(srv.URL+"/x"), "https://trader.example.com", Message{Payload: []byte("{}")})
	if err == nil || hit {
		t.Fatalf("sent to %s: err %v, hit %v", srv.URL, err, hit)
	}
}
