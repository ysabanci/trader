package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"trader/internal/notify"
)

// fakePushService stands in for a browser's push service: it keeps what it
// is sent and answers with status.
type fakePushService struct {
	mu     sync.Mutex
	got    []*http.Request
	bodies [][]byte
	status int
}

func (f *fakePushService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.got, f.bodies = append(f.got, r), append(f.bodies, b)
	status := f.status
	f.mu.Unlock()
	w.WriteHeader(status)
}

func (f *fakePushService) last() (*http.Request, []byte, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.got) == 0 {
		return nil, nil, 0
	}
	return f.got[len(f.got)-1], f.bodies[len(f.bodies)-1], len(f.got)
}

// pushBrowser is the receiving end: the keys a browser subscribes with,
// and how it opens what arrives (RFC 8291 from the browser's side).
type pushBrowser struct {
	priv *ecdh.PrivateKey
	auth []byte
}

func newPushBrowser(t *testing.T) pushBrowser {
	t.Helper()
	p, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)
	return pushBrowser{p, auth}
}

// subscription is the body a page posts: PushSubscription.toJSON().
func (b pushBrowser) subscription(endpoint string) string {
	enc := base64.RawURLEncoding.EncodeToString
	j, _ := json.Marshal(map[string]any{"endpoint": endpoint, "expirationTime": nil,
		"keys": map[string]string{"p256dh": enc(b.priv.PublicKey().Bytes()), "auth": enc(b.auth)}})
	return string(j)
}

func (b pushBrowser) open(t *testing.T, body []byte) map[string]any {
	t.Helper()
	if len(body) < 86 || body[20] != 65 {
		t.Fatalf("başlık: %d bayt", len(body))
	}
	salt := body[:16]
	sender, err := ecdh.P256().NewPublicKey(body[21:86])
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := b.priv.ECDH(sender)
	ikm, _ := hkdf.Key(sha256.New, shared, b.auth, "WebPush: info\x00"+string(b.priv.PublicKey().Bytes())+string(sender.Bytes()), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, body[86:], nil)
	if err != nil || len(plain) == 0 || plain[len(plain)-1] != 2 {
		t.Fatalf("açılamadı: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(plain[:len(plain)-1], &m); err != nil {
		t.Fatalf("yük: %q %v", plain, err)
	}
	return m
}

// pushEnv is a signed-in account with notifications enabled, sending to a
// fake push service.
func pushEnv(t *testing.T) (*authEnv, *http.Cookie, *fakePushService, string) {
	t.Helper()
	e := newAuthEnv(t)
	svc := &fakePushService{status: http.StatusCreated}
	ts := httptest.NewTLSServer(svc)
	t.Cleanup(ts.Close)
	if err := e.srv.EnablePush(); err != nil {
		t.Fatal(err)
	}
	e.srv.push.sender.Client = ts.Client()
	e.srv.push.sender.Allow = func(endpoint string) error {
		if strings.HasPrefix(endpoint, ts.URL+"/") {
			return nil
		}
		return io.EOF
	}
	_, cookie := e.login(reqOpts{})
	if cookie == nil {
		t.Fatal("giriş yapılamadı")
	}
	return e, cookie, svc, ts.URL
}

func (e *authEnv) post(path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	return e.do("POST", path, reqOpts{body: body, cookie: cookie, site: "same-origin"})
}

func (e *authEnv) waitPush() { e.srv.push.wg.Wait() }

// TestPushReachesTheBrowsersAnAccountTurnedOn: a page subscribes with what
// its browser gave it; the account's messages then reach that browser,
// encrypted to it, alongside Telegram; a subscription its push service has
// dropped is forgotten; signing out drops the browser.
func TestPushReachesTheBrowsersAnAccountTurnedOn(t *testing.T) {
	e, cookie, svc, base := pushEnv(t)
	u, _ := e.st.UserByEmail(testEmail)
	b := newPushBrowser(t)
	endpoint := base + "/push/abc"

	var list struct {
		Push struct {
			Available bool
			Key       string
			Devices   int
		}
	}
	json.Unmarshal(e.do("GET", "/api/alerts", reqOpts{cookie: cookie}).Body.Bytes(), &list)
	if key, _ := base64.RawURLEncoding.DecodeString(list.Push.Key); !list.Push.Available || len(key) != 65 || key[0] != 4 || list.Push.Devices != 0 {
		t.Fatalf("başlangıç: %+v", list.Push)
	}
	if e.srv.Reaches(u.Owner()) {
		t.Fatal("hiçbir yol yokken ulaşıyor sayıldı")
	}

	// Addresses outside the push services, and keys that are not keys, are
	// refused.
	for _, bad := range []string{
		b.subscription("https://127.0.0.1:1/x"),
		strings.Replace(b.subscription(endpoint), `"auth":"`, `"auth":"AA`, 1),
		`{"endpoint":"` + endpoint + `","keys":{"p256dh":"BAAA","auth":"AAAAAAAAAAAAAAAAAAAAAA"}}`,
	} {
		if w := e.post("/api/push/subscribe", bad, cookie); w.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", bad, w.Code, w.Body)
		}
	}
	if w := e.post("/api/push/subscribe", b.subscription(endpoint), cookie); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"devices":1`) {
		t.Fatalf("abone: %d %s", w.Code, w.Body)
	}
	hereAs := func(ep string, c *http.Cookie) bool {
		var r struct{ Here bool }
		json.Unmarshal(e.post("/api/push/here", `{"endpoint":"`+ep+`"}`, c).Body.Bytes(), &r)
		return r.Here
	}
	here := func(ep string) bool { return hereAs(ep, cookie) }
	if !here(endpoint) || here(base+"/push/other") {
		t.Fatal("here: bu tarayıcı tanınmadı ya da başkası tanındı")
	}
	if !e.srv.Reaches(u.Owner()) || !contains(e.srv.NotifyOwners(), u.Owner()) {
		t.Fatal("abone olan hesaba ulaşılmıyor sayıldı")
	}

	// A message reaches the browser, readable by it alone.
	if !e.srv.Tell(u.Owner(), notify.KindAlert, "🔔 BTCUSDT 43.500 üstüne çıktı\nFiyat: 43.512 <hızlı>") {
		t.Fatal("Tell: hiçbir yere gitmedi sayıldı")
	}
	e.waitPush()
	r, body, n := svc.last()
	if n != 1 || r.URL.Path != "/push/abc" || r.Header.Get("Content-Encoding") != "aes128gcm" || r.Header.Get("Urgency") != "high" ||
		!strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") || r.Header.Get("TTL") == "" {
		t.Fatalf("istek: %d %v", n, r)
	}
	if m := b.open(t, body); m["title"] != "🔔 BTCUSDT 43.500 üstüne çıktı" || m["body"] != "Fiyat: 43.512 <hızlı>" || m["kind"] != "alert" {
		t.Fatalf("bildirim: %v", m)
	}

	// "Deneme bildirimi" and the device's own test reach it too.
	if w := e.post("/api/alerts/test", "", cookie); !strings.Contains(w.Body.String(), `"push":true`) {
		t.Fatalf("deneme: %s", w.Body)
	}
	e.waitPush()
	if w := e.post("/api/push/test", `{"endpoint":"`+endpoint+`"}`, cookie); w.Code != http.StatusNoContent {
		t.Fatalf("cihaz denemesi: %d %s", w.Code, w.Body)
	}
	if _, body, n := svc.last(); n != 3 || b.open(t, body)["tag"] != "test" {
		t.Fatalf("cihaz denemesi gitmedi: %d", n)
	}
	if w := e.post("/api/push/test", `{"endpoint":"`+base+`/push/other"}`, cookie); w.Code != http.StatusNotFound {
		t.Fatalf("başka cihaz denendi: %d", w.Code)
	}

	// The push service no longer knows the browser: it is forgotten.
	svc.mu.Lock()
	svc.status = http.StatusGone
	svc.mu.Unlock()
	e.srv.Tell(u.Owner(), notify.KindNews, "x")
	e.waitPush()
	if subs, _ := e.st.PushSubsOf(u.Owner()); len(subs) != 0 {
		t.Fatalf("410'dan sonra %d abonelik kaldı", len(subs))
	}
	svc.mu.Lock()
	svc.status = http.StatusCreated
	svc.mu.Unlock()

	// Turned off on the page, then on again and signed out of: gone both times.
	e.post("/api/push/subscribe", b.subscription(endpoint), cookie)
	if w := e.post("/api/push/unsubscribe", `{"endpoint":"`+endpoint+`"}`, cookie); w.Code != http.StatusOK || here(endpoint) {
		t.Fatalf("kapatma: %d %s", w.Code, w.Body)
	}
	e.post("/api/push/subscribe", b.subscription(endpoint), cookie)
	if w := e.post("/api/auth/logout", "", cookie); w.Code != http.StatusNoContent {
		t.Fatalf("çıkış: %d", w.Code)
	}
	if subs, _ := e.st.PushSubsOf(u.Owner()); len(subs) != 0 {
		t.Fatalf("çıkıştan sonra %d abonelik kaldı", len(subs))
	}

	// Signing in again on the same browser — after a day away — keeps its
	// notifications on.
	devices := func() int { subs, _ := e.st.PushSubsOf(u.Owner()); return len(subs) }
	_, c1 := e.login(reqOpts{})
	e.post("/api/push/subscribe", b.subscription(endpoint), c1)
	_, c2 := e.login(reqOpts{cookie: c1})
	if c2 == nil || devices() != 1 {
		t.Fatalf("yeniden girişte abonelik düştü: %d", devices())
	}
	// Its cookie long gone, the browser signs in afresh; the page asks
	// about it and binds it to the new session, which then signing out of
	// stops it — the older one does not.
	_, c3 := e.login(reqOpts{})
	if !hereAs(endpoint, c3) {
		t.Fatal("yeni oturumda bu tarayıcı tanınmadı")
	}
	e.post("/api/auth/logout", "", c2)
	if devices() != 1 {
		t.Fatal("eski oturumdan çıkış, yeni oturuma bağlanan aboneliği götürdü")
	}
	e.post("/api/auth/logout", "", c3)
	if devices() != 0 {
		t.Fatal("bağlı olduğu oturumdan çıkınca abonelik kaldı")
	}
}

// TestPushKeyStaysAcrossRestarts: a browser subscribed with the server's
// key; a restart must not make a new one, or every subscription would stop.
func TestPushKeyStaysAcrossRestarts(t *testing.T) {
	e := newAuthEnv(t)
	if err := e.srv.EnablePush(); err != nil {
		t.Fatal(err)
	}
	first := e.srv.push.key
	if err := e.srv.EnablePush(); err != nil {
		t.Fatal(err)
	}
	if e.srv.push.key != first {
		t.Fatal("yeniden başlayınca anahtar değişti")
	}
}

// A long message still fits a push message, cut on a character boundary.
func TestPushMessageFits(t *testing.T) {
	m := pushMessage(notify.KindNews, "Başlık\n"+strings.Repeat("ğ\"<", 3000))
	var p map[string]string
	if err := json.Unmarshal(m.Payload, &p); err != nil || len(m.Payload) > 3800 || !strings.HasSuffix(p["body"], "…") || p["title"] != "Başlık" {
		t.Fatalf("%d bayt, %v", len(m.Payload), err)
	}
	if m.Urgency != "normal" || m.TTL.Hours() != 1 {
		t.Fatalf("haber: %s %v", m.Urgency, m.TTL)
	}
	if clip("ağaç", 4) != "a…" {
		t.Fatalf("clip: %q", clip("ağaç", 4))
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
