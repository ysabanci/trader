package server

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"trader/internal/market"
)

func klServer(t *testing.T) http.Handler {
	return newServer(t, &stubProvider{name: "binance", ivs: []market.Interval{market.Min15, market.Hour1}})
}

func TestKeyLevelsLive(t *testing.T) {
	w, body := do(t, klServer(t), "GET", "/api/keylevels?symbol=BTCUSDT", "")
	wantStatus(t, w, http.StatusOK)
	if body["symbol"] != "binance:BTCUSDT" || body["clock"] != "utc" || body["replay"] != false {
		t.Fatalf("bad header: symbol=%v clock=%v replay=%v", body["symbol"], body["clock"], body["replay"])
	}
	frames, _ := body["frames"].([]any)
	if len(frames) != 5 {
		t.Fatalf("want five frames, got %v", body["frames"])
	}
	day := frames[0].(map[string]any)
	if day["frame"] != "day" || day["current"] == nil || day["prev"] == nil {
		t.Fatalf("want today and yesterday, got %v", day)
	}
	if n := day["stats"].(map[string]any)["n"].(float64); n != 20 {
		t.Errorf("daily stats over %v periods, want 20", n)
	}
	if sessions, _ := body["sessions"].([]any); len(sessions) != 5 {
		t.Fatalf("want the five killzones, got %v", body["sessions"])
	}
	if ref := body["refreshAt"].(float64); int64(ref) <= time.Now().Unix() {
		t.Errorf("refreshAt %v must be in the future", ref)
	}
}

func TestKeyLevelsReplayStopsAtTheMoment(t *testing.T) {
	// Half past an hour, ten days ago: the hour bar holding it has not closed.
	at := time.Now().UTC().Add(-240 * time.Hour).Truncate(time.Hour).Add(30 * time.Minute)
	w, body := do(t, klServer(t), "GET", "/api/keylevels?symbol=BTCUSDT&at="+strconv.FormatInt(at.Unix(), 10), "")
	wantStatus(t, w, http.StatusOK)
	if body["replay"] != true || int64(body["at"].(float64)) != at.Unix() {
		t.Fatalf("want a replay reading at %d, got replay=%v at=%v", at.Unix(), body["replay"], body["at"])
	}
	day := body["frames"].([]any)[0].(map[string]any)["current"].(map[string]any)
	if end := int64(day["end"].(float64)); end != at.Unix() {
		t.Errorf("today ends at %d, want exactly the replayed moment %d (15m bars fill the last half hour)", end, at.Unix())
	}
}

func TestKeyLevelsFutureMomentIsLive(t *testing.T) {
	at := time.Now().Add(time.Hour).Unix()
	w, body := do(t, klServer(t), "GET", "/api/keylevels?symbol=BTCUSDT&at="+strconv.FormatInt(at, 10), "")
	wantStatus(t, w, http.StatusOK)
	if body["replay"] != false {
		t.Fatalf("a moment past now is the present, got replay=%v", body["replay"])
	}
}

func TestKeyLevelsRejectsBadInput(t *testing.T) {
	h := klServer(t)
	w, _ := do(t, h, "GET", "/api/keylevels", "")
	wantStatus(t, w, http.StatusBadRequest)
	w, _ = do(t, h, "GET", "/api/keylevels?symbol=BTCUSDT&at=dun", "")
	wantStatus(t, w, http.StatusBadRequest)
}
