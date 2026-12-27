package auth

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestHashRoundTrip(t *testing.T) {
	ctx := context.Background()
	h, err := HashPassword(ctx, "kalem-bulut-armut-47")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("beklenmeyen biçim: %s", h)
	}
	if err := VerifyPassword(ctx, h, "kalem-bulut-armut-47"); err != nil {
		t.Fatalf("doğru şifre reddedildi: %v", err)
	}
	if err := VerifyPassword(ctx, h, "kalem-bulut-armut-48"); !errors.Is(err, ErrMismatch) {
		t.Fatalf("yanlış şifre: %v", err)
	}
	h2, _ := HashPassword(ctx, "kalem-bulut-armut-47")
	if h == h2 {
		t.Fatal("aynı şifre aynı özeti verdi: tuz kullanılmıyor")
	}
}

func TestVerifyRejectsHostileHashes(t *testing.T) {
	ctx := context.Background()
	for _, h := range []string{
		"",
		"$2a$10$abcdefghijklmnopqrstuv", // bcrypt
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$a2V5a2V5a2V5a2V5a2V5",     // wrong variant
		"$argon2id$v=19$m=99999999,t=2,p=1$c2FsdHNhbHQ$a2V5a2V5a2V5a2V5a2V5", // absurd memory
		"$argon2id$v=19$m=19456,t=999,p=1$c2FsdHNhbHQ$a2V5a2V5a2V5a2V5a2V5",  // absurd time
		"$argon2id$v=19$m=19456,t=2,p=1$!!!$a2V5",
	} {
		if err := VerifyPassword(ctx, h, "x"); err == nil || errors.Is(err, ErrMismatch) {
			t.Errorf("%q: bozuk özet kabul edildi ya da eşleşmeme sanıldı: %v", h, err)
		}
	}
}

// TestUnknownAccountCostsTheSame guards the timing half of the uniform error:
// an address with no account must do a full verification too.
func TestUnknownAccountCostsTheSame(t *testing.T) {
	ctx := context.Background()
	h, _ := HashPassword(ctx, "gercek-sifre-uzun-1")
	timed := func(f func()) time.Duration {
		s := time.Now()
		f()
		return time.Since(s)
	}
	// In turn, and the fastest of each: on a busy machine either may be slow at
	// any moment, but neither is ever faster than it is.
	real, burn := time.Hour, time.Hour
	for i := range 30 {
		real = min(real, timed(func() { VerifyPassword(ctx, h, "yanlis-sifre-uzun-1") }))
		burn = min(burn, timed(func() { BurnVerify(ctx, "yanlis-sifre-uzun-1") }))
		if ratio := float64(burn) / float64(real); i >= 4 && ratio > 0.6 && ratio < 1.6 {
			return
		}
	}
	t.Fatalf("hesap yokken süre farklı: gerçek %v, sahte %v", real, burn)
}

func TestHashingIsBounded(t *testing.T) {
	// Fill every slot, then a new hash must wait and honour cancellation.
	for i := 0; i < maxConcurrentHashes; i++ {
		hashSlots <- struct{}{}
	}
	defer func() {
		for i := 0; i < maxConcurrentHashes; i++ {
			<-hashSlots
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := HashPassword(ctx, "herhangi-bir-sifre"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("dolu yuvada bekleyip iptal edilmeliydi: %v", err)
	}
}

func TestPasswordPolicy(t *testing.T) {
	ok := []string{
		"kalem-bulut-armut-deniz-47",
		"şğüöçı-çok-güzel", // 16 characters, more bytes: counted as characters
		"Xk9#mP2$vL7@qR4!",
	}
	for _, p := range ok {
		if err := CheckPassword(p, "yigit@example.com"); err != nil {
			t.Errorf("%q reddedildi: %v", p, err)
		}
	}
	bad := map[string]string{
		"kisa-sifre":              "uzunluk",
		"şğüöçışğüöç":             "11 karakter, 22 bayt",
		"password1234":            "yaygın",
		"Qwerty123456":            "yaygın, büyük harf fark etmez",
		"aaaaaaaaaaaaaaa":         "tekrar",
		"abcabcabcabcabc":         "kalıp",
		"121212121212":            "kalıp",
		"yigitsabanci-2026":       "e-postayı içeriyor",
		strings.Repeat("x9", 600): "çok uzun",
	}
	for p, why := range bad {
		if err := CheckPassword(p, "yigitsabanci@example.com"); err == nil {
			t.Errorf("%q kabul edildi (%s)", p, why)
		}
	}
}

func TestSessionTokens(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		tok, h, err := NewSessionToken()
		if err != nil {
			t.Fatal(err)
		}
		if len(tok) != 43 || len(h) != 64 {
			t.Fatalf("uzunluk: token %d, özet %d", len(tok), len(h))
		}
		if seen[tok] {
			t.Fatal("tekrar eden token")
		}
		seen[tok] = true
		if HashToken(tok) != h || h == tok {
			t.Fatal("özet tutarsız")
		}
	}
}

func TestThrottleBacksOffButNeverLocks(t *testing.T) {
	th := NewThrottle(3, time.Second, 15*time.Minute, time.Hour)
	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	const k = "acct:x"

	for i := 0; i < 3; i++ {
		if w := th.Wait(k, now); w != 0 {
			t.Fatalf("serbest deneme %d beklemeli çıktı: %v", i, w)
		}
		th.Fail(k, now)
	}
	if w := th.Wait(k, now); w != 0 {
		t.Fatalf("üç serbest hatadan sonra hemen bekleme olmamalı: %v", w)
	}
	th.Fail(k, now) // 4th: 1s
	if w := th.Wait(k, now); w != time.Second {
		t.Fatalf("4. hata 1 sn beklemeliydi: %v", w)
	}
	var last time.Duration
	for i := 0; i < 20; i++ {
		th.Fail(k, now)
		last = th.Wait(k, now)
	}
	if last != 15*time.Minute {
		t.Fatalf("tavan 15 dk olmalı: %v", last)
	}
	// Never a lock: once the ceiling passes, an attempt is allowed.
	if w := th.Wait(k, now.Add(15*time.Minute)); w != 0 {
		t.Fatalf("tavandan sonra hâlâ bekliyor: %v", w)
	}
	th.Reset(k)
	if th.Failures(k) != 0 || th.Wait(k, now) != 0 {
		t.Fatal("başarı anahtarı sıfırlamadı")
	}
}

// TestThrottleStaysBounded: a flood of new keys cannot grow the map past its
// cap, and a key already being slowed down keeps its state through it.
func TestThrottleStaysBounded(t *testing.T) {
	th := NewThrottle(0, time.Minute, time.Hour, 24*time.Hour)
	now := time.Now()
	th.Fail("acct:hedef", now) // under an active delay
	for i := 0; i < maxEntries+5000; i++ {
		th.Fail("acct:rastgele-"+strconv.Itoa(i), now)
	}
	if n := len(th.entries); n > maxEntries {
		t.Fatalf("harita sınırı aştı: %d", n)
	}
	if th.Wait("acct:hedef", now) == 0 {
		t.Fatal("saldırı altındaki hesabın beklemesi silindi")
	}
}

func TestUsernameRules(t *testing.T) {
	for _, u := range []string{"ali", "Ali_Veli", "trader.fan", "a1b", "x_y.z9"} {
		if err := CheckUsername(u); err != nil {
			t.Errorf("%q reddedildi: %v", u, err)
		}
	}
	for _, u := range []string{"al", "_ali", "ali_", ".ali", "ali..veli", "ali._v", "ali veli", "ali@x",
		"çağrı", "admin", "Trader", strings.Repeat("a", 21)} {
		if err := CheckUsername(u); err == nil {
			t.Errorf("%q kabul edildi", u)
		}
	}
}

func TestNameRules(t *testing.T) {
	for in, want := range map[string]string{
		"  Yiğit   ": "Yiğit", "Ayşe  Nur": "Ayşe Nur", "Çağrı-Can": "Çağrı-Can", "O'Neil": "O'Neil",
	} {
		if got, err := CleanName(in, "ad"); err != nil || got != want {
			t.Errorf("%q → %q %v, beklenen %q", in, got, err, want)
		}
	}
	for _, in := range []string{"A", "Ali3", "<script>", "Ali--Veli", "-Ali", "Ali-", strings.Repeat("a", 51), "Ali​Veli"} {
		if _, err := CleanName(in, "ad"); err == nil {
			t.Errorf("%q kabul edildi", in)
		}
	}
}

func TestWindowLimiter(t *testing.T) {
	w := NewWindow(3, time.Hour)
	now := time.Now()
	for i := 0; i < 3; i++ {
		if !w.Allow("k", now) {
			t.Fatalf("%d. olay reddedildi", i+1)
		}
	}
	if w.Allow("k", now.Add(time.Minute)) {
		t.Fatal("sınır aşıldı")
	}
	if !w.Allow("baska", now) {
		t.Fatal("başka anahtar etkilendi")
	}
	if !w.Allow("k", now.Add(time.Hour)) {
		t.Fatal("pencere yenilenmedi")
	}
}

func TestThrottleForgetsIdleKeys(t *testing.T) {
	th := NewThrottle(0, time.Second, time.Minute, 10*time.Minute)
	now := time.Now()
	for i := 0; i < 1000; i++ {
		th.Fail(string(rune('a'+i%26))+string(rune(i)), now)
	}
	th.Wait("x", now.Add(time.Hour))
	if n := len(th.entries); n != 0 {
		t.Fatalf("boştaki anahtarlar temizlenmedi: %d kaldı", n)
	}
}
