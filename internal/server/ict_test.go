package server

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestICTReading(t *testing.T) {
	h := klServer(t)
	w, body := do(t, h, "GET", "/api/ict?symbol=BTCUSDT&interval=15m&swing=99", "")
	wantStatus(t, w, http.StatusOK)
	if body["symbol"] != "binance:BTCUSDT" || body["interval"] != "15m" || body["replay"] != false {
		t.Fatalf("bad header: %v %v %v", body["symbol"], body["interval"], body["replay"])
	}
	if n := int(body["bars"].(float64)); n != ictBars {
		t.Errorf("read %d bars, want the last %d", n, ictBars)
	}
	if sw := body["options"].(map[string]any)["swing"].(float64); sw != 20 {
		t.Errorf("swing is clamped to 20, got %v", sw)
	}
	for _, k := range []string{"gaps", "pools", "breaks"} {
		if _, ok := body[k].([]any); !ok {
			t.Errorf("%s must be a list, even empty: %v", k, body[k])
		}
	}
}

func TestICTReadsClosedBarsOnly(t *testing.T) {
	h := klServer(t)
	// Ten minutes into a 15-minute bar, a week ago: that bar is not done.
	at := time.Now().UTC().Add(-7 * 24 * time.Hour).Truncate(15 * time.Minute).Add(10 * time.Minute)
	w, body := do(t, h, "GET", "/api/ict?symbol=BTCUSDT&interval=15m&at="+strconv.FormatInt(at.Unix(), 10), "")
	wantStatus(t, w, http.StatusOK)
	if body["replay"] != true {
		t.Fatalf("a past moment is a replay")
	}
	first := int64(body["first"].(float64))
	n := int64(body["bars"].(float64))
	last := first + (n-1)*900
	if last+900 > at.Unix() {
		t.Errorf("the last bar read closes at %d, after the replayed moment %d", last+900, at.Unix())
	}
	if at.Unix()-(last+900) >= 900 {
		t.Errorf("the last closed bar before the moment is missing: last close %d, moment %d", last+900, at.Unix())
	}
}

func TestICTRejectsBadInput(t *testing.T) {
	h := klServer(t)
	w, _ := do(t, h, "GET", "/api/ict?symbol=BTCUSDT", "")
	wantStatus(t, w, http.StatusBadRequest)
	w, _ = do(t, h, "GET", "/api/ict?interval=15m", "")
	wantStatus(t, w, http.StatusBadRequest)
	w, _ = do(t, h, "GET", "/api/ict?symbol=BTCUSDT&interval=7m", "")
	wantStatus(t, w, http.StatusBadRequest)
}
