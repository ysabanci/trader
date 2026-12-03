package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func errResponse(t *testing.T, status int, err error) map[string]string {
	t.Helper()
	w := httptest.NewRecorder()
	writeErr(w, status, err)
	if w.Code != status {
		t.Fatalf("status %d, %d bekleniyordu", w.Code, status)
	}
	var body map[string]string
	if e := json.Unmarshal(w.Body.Bytes(), &body); e != nil {
		t.Fatal(e)
	}
	return body
}

// TestErrorsCarryACode: every status maps to its code; a 4xx keeps the
// words written for the user.
func TestErrorsCarryACode(t *testing.T) {
	for status, code := range map[int]string{
		400: CodeInvalid, 401: CodeUnauthenticated, 403: CodeForbidden, 404: CodeNotFound, 409: CodeConflict,
		413: CodeTooLarge, 422: CodeInvalid, 429: CodeRateLimited, 500: CodeInternal, 502: CodeUpstream, 503: CodeUnavailable, 504: CodeUpstream,
	} {
		body := errResponse(t, status, errors.New("x"))
		if body["code"] != code {
			t.Fatalf("%d → %q, %q bekleniyordu", status, body["code"], code)
		}
	}
	if b := errResponse(t, 400, errors.New("giriş fiyatı pozitif olmalı")); b["error"] != "giriş fiyatı pozitif olmalı" || b["ref"] != "" {
		t.Fatalf("4xx metni değişti: %v", b)
	}
}

// TestServerTroubleStaysInTheLog: a 5xx's own text (a database message, a
// provider's URL) reaches the log under a reference, never the user; a
// sentence written for the user (say) and a 503's do.
func TestServerTroubleStaysInTheLog(t *testing.T) {
	var logged bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(prev) })

	b := errResponse(t, http.StatusInternalServerError, errors.New("database is locked: SELECT * FROM users"))
	if b["error"] != msgInternal || len(b["ref"]) != 6 || !strings.Contains(logged.String(), b["ref"]) || !strings.Contains(logged.String(), "database is locked") {
		t.Fatalf("500 sızdı ya da kayda geçmedi: %v · %q", b, logged.String())
	}
	b = errResponse(t, http.StatusBadGateway, errors.New(`Get "https://api.binance.com/api/v3/klines?symbol=BTCUSDT": http: server gave HTTP response to HTTPS client`))
	if b["error"] != msgUpstream || strings.Contains(b["error"], "binance") {
		t.Fatalf("502 sızdı: %v", b)
	}
	if b = errResponse(t, http.StatusInternalServerError, say("şifre değişti, yeniden giriş yapın")); b["error"] != "şifre değişti, yeniden giriş yapın" || b["ref"] == "" {
		t.Fatalf("kullanıcıya yazılan metin gizlendi: %v", b)
	}
	if b = errResponse(t, http.StatusServiceUnavailable, errors.New("demo hesap kapalı")); b["error"] != "demo hesap kapalı" {
		t.Fatalf("503 metni değişti: %v", b)
	}
}
