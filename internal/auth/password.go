// Package auth holds the pieces of sign-in that do not depend on HTTP or the
// database: password hashing and policy, session tokens, and the throttle that
// slows down guessing.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters: OWASP's recommended minimum (19 MiB, two passes, one
// lane). The service runs under MemoryMax=512M, so the memory cost is chosen
// together with maxConcurrentHashes below: the two together bound what a flood
// of login attempts can make the process allocate.
const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonKeyLen    = 32
	argonSaltLen   = 16
)

// maxConcurrentHashes caps simultaneous hashing. Every attempt hashes — even
// one for an address that does not exist, so timing does not tell them apart —
// which makes hashing the one thing an anonymous caller can make the server do
// at will. Queued attempts wait rather than allocate.
const maxConcurrentHashes = 2

var hashSlots = make(chan struct{}, maxConcurrentHashes)

// ErrMismatch is returned when a password does not match its hash.
var ErrMismatch = errors.New("şifre eşleşmiyor")

// HashPassword returns an encoded argon2id hash in the PHC string format, so
// the parameters travel with the hash and can be raised later without breaking
// stored ones.
func HashPassword(ctx context.Context, password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := derive(ctx, password, salt, argonMemoryKiB, argonTime, argonThreads, argonKeyLen)
	if err != nil {
		return "", err
	}
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword reports whether password matches encoded. The comparison is
// constant-time; a malformed hash is an error, not a mismatch.
func VerifyPassword(ctx context.Context, encoded, password string) error {
	p, err := parseHash(encoded)
	if err != nil {
		return err
	}
	key, err := derive(ctx, password, p.salt, p.memory, p.time, p.threads, uint32(len(p.key)))
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(key, p.key) != 1 {
		return ErrMismatch
	}
	return nil
}

// dummyHash is verified against when the account does not exist, so an unknown
// address costs the same time as a wrong password. Its password is random and
// never stored; nothing can match it.
var dummyHash = func() string {
	pw := make([]byte, 24)
	rand.Read(pw)
	h, err := HashPassword(context.Background(), string(pw))
	if err != nil {
		panic(err)
	}
	return h
}()

// BurnVerify spends the same work as a real verification and always fails.
func BurnVerify(ctx context.Context, password string) {
	_ = VerifyPassword(ctx, dummyHash, password)
}

func derive(ctx context.Context, password string, salt []byte, memory, time uint32, threads uint8, keyLen uint32) ([]byte, error) {
	select {
	case hashSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-hashSlots }()
	return argon2.IDKey([]byte(password), salt, time, memory, threads, keyLen), nil
}

type params struct {
	memory  uint32
	time    uint32
	threads uint8
	salt    []byte
	key     []byte
}

// Bounds on parameters read back from storage. A hash is only ever written by
// this package, but refusing absurd values keeps a corrupted or tampered row
// from turning a login into a gigabyte allocation.
const (
	maxMemoryKiB = 256 * 1024
	maxTime      = 10
)

func parseHash(encoded string) (params, error) {
	var p params
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return p, errors.New("tanınmayan şifre özeti")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return p, errors.New("desteklenmeyen argon2 sürümü")
	}
	var threads uint32
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &threads); err != nil {
		return p, errors.New("bozuk argon2 parametreleri")
	}
	if p.memory == 0 || p.memory > maxMemoryKiB || p.time == 0 || p.time > maxTime || threads == 0 || threads > 16 {
		return p, errors.New("argon2 parametreleri sınır dışında")
	}
	p.threads = uint8(threads)
	var err error
	if p.salt, err = base64.RawStdEncoding.DecodeString(parts[4]); err != nil || len(p.salt) < 8 {
		return p, errors.New("bozuk tuz")
	}
	if p.key, err = base64.RawStdEncoding.DecodeString(parts[5]); err != nil || len(p.key) < 16 {
		return p, errors.New("bozuk özet")
	}
	return p, nil
}

/* ── policy ─────────────────────────────────────────────────────────────── */

// MinPasswordLength is counted in characters, not bytes: a Turkish passphrase
// should not reach the minimum sooner because ş and ğ take two bytes each.
const MinPasswordLength = 12

// maxPasswordBytes bounds the input to the hash. Argon2 accepts any length,
// but there is no reason to let a request make it chew through megabytes.
const maxPasswordBytes = 1024

// CheckPassword applies the policy: long enough, not absurdly long, and not one
// of the passwords every guessing list starts with. There are deliberately no
// composition rules — they push people toward "Trader2026!" rather than toward
// anything harder to guess.
func CheckPassword(password, email string) error {
	if len(password) > maxPasswordBytes {
		return errors.New("şifre çok uzun")
	}
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return fmt.Errorf("şifre en az %d karakter olmalı", MinPasswordLength)
	}
	lower := strings.ToLower(password)
	if commonPasswords[lower] {
		return errors.New("bu şifre çok yaygın, tahmin listelerinin başında")
	}
	if repetitive(lower) {
		return errors.New("şifre tek bir karakterin ya da kısa bir kalıbın tekrarı olamaz")
	}
	if local, _, ok := strings.Cut(strings.ToLower(strings.TrimSpace(email)), "@"); ok && len(local) >= 4 && strings.Contains(lower, local) {
		return errors.New("şifre e-posta adresini içeremez")
	}
	return nil
}

// repetitive catches "aaaaaaaaaaaa", "abcabcabcabc" and "121212121212":
// strings built from a period of three characters or fewer.
func repetitive(s string) bool {
	r := []rune(s)
	for period := 1; period <= 3; period++ {
		ok := true
		for i := period; i < len(r); i++ {
			if r[i] != r[i-period] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// commonPasswords are frequent entries at or above the minimum length, taken
// from the top of public breach-frequency lists. Shorter ones are already
// refused by length.
var commonPasswords = func() map[string]bool {
	m := map[string]bool{}
	for _, p := range []string{
		"123456789012", "1234567890123", "12345678901234", "123456789123",
		"1q2w3e4r5t6y", "1qaz2wsx3edc", "qwertyuiop12", "qwertyuiop123",
		"qwerty123456", "qwertyuiopas", "asdfghjkl123", "zxcvbnm12345",
		"password1234", "password12345", "password123!", "passw0rd1234",
		"iloveyou1234", "abcdefghijkl", "abcd12345678", "abc123456789",
		"administrator", "admin1234567", "letmein12345", "welcome12345",
		"football1234", "baseball1234", "superman1234", "sunshine1234",
		"trustno11234", "princess1234", "starwars1234", "monkey123456",
		"qazwsxedcrfv", "q1w2e3r4t5y6", "1a2b3c4d5e6f", "987654321012",
		"sifre1234567", "sifresifre12", "parola123456", "123456sifre1",
		"galatasaray1", "fenerbahce19", "fenerbahce1907", "galatasaray1905",
		"besiktas1903", "trabzonspor1", "ankara123456", "istanbul1234",
		"turkiye12345", "trader123456", "bitcoin12345", "tradingview1",
	} {
		m[p] = true
	}
	return m
}()
