package server

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
)

// Every error the API returns carries a code a client can act on, one per
// kind of trouble, beside the sentence a person reads:
//
//	{"error": "…", "code": "not_found"}
//
// A 4xx says what was wrong with the request in words written for the user,
// as it always did. A 5xx is the server's or a provider's trouble: its raw
// text (a database message, a provider's URL) stays in the log under a short
// reference, and the user reads a plain sentence with that reference, which
// is what they can quote back — unless the handler wrote the sentence for
// them (say).
const (
	CodeInvalid         = "invalid"         // 400, and anything 4xx not below
	CodeUnauthenticated = "unauthenticated" // 401
	CodeForbidden       = "forbidden"       // 403
	CodeNotFound        = "not_found"       // 404
	CodeConflict        = "conflict"        // 409
	CodeTooLarge        = "too_large"       // 413
	CodeRateLimited     = "rate_limited"    // 429
	CodeUpstream        = "upstream"        // 502, 504: a data provider
	CodeUnavailable     = "unavailable"     // 503: something switched off or busy
	CodeInternal        = "internal"        // any other 5xx
)

func errCode(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return CodeUnauthenticated
	case http.StatusForbidden:
		return CodeForbidden
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusConflict:
		return CodeConflict
	case http.StatusRequestEntityTooLarge:
		return CodeTooLarge
	case http.StatusTooManyRequests:
		return CodeRateLimited
	case http.StatusBadGateway, http.StatusGatewayTimeout:
		return CodeUpstream
	case http.StatusServiceUnavailable:
		return CodeUnavailable
	}
	if status >= 500 {
		return CodeInternal
	}
	return CodeInvalid
}

// publicErr is an error whose text was written for the user.
type publicErr string

func (e publicErr) Error() string { return string(e) }

// say is an error the user may read as it is, even on a 5xx: "şifre değişti,
// yeniden giriş yapın" tells them what to do; a database's message does not.
func say(msg string) error { return publicErr(msg) }

// Plain sentences for a 5xx whose own text is not for the user.
const (
	msgInternal = "Sunucuda bir sorun oldu; biraz sonra tekrar dene."
	msgUpstream = "Veri kaynağına şu an ulaşılamıyor; biraz sonra tekrar dene."
)

// errorBody is what writeErr sends, and logs for a 5xx.
func errorBody(status int, err error) map[string]string {
	body := map[string]string{"error": err.Error(), "code": errCode(status)}
	if status < 500 || status == http.StatusServiceUnavailable {
		return body // written for the user, every one of them
	}
	ref := newRef()
	body["ref"] = ref
	log.Printf("hata %s: %d %s: %v", ref, status, body["code"], err)
	var pe publicErr
	if !errors.As(err, &pe) {
		body["error"] = msgInternal
		if body["code"] == CodeUpstream {
			body["error"] = msgUpstream
		}
	}
	return body
}

// newRef is a short reference tying a user's report to the log line.
func newRef() string {
	b := make([]byte, 3)
	rand.Read(b)
	return hex.EncodeToString(b)
}
