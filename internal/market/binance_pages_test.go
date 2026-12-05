package market

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestBinanceLongWindowsArePagedTogether: a window of several pages is read
// with up to four requests at once, and the pages join without a bar lost or
// repeated; a page that fails fails the window.
func TestBinanceLongWindowsArePagedTogether(t *testing.T) {
	var (
		mu             sync.Mutex
		inFlight, most int
		requests       int
		failFrom       int64 = -1
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		from, _ := strconv.ParseInt(q.Get("startTime"), 10, 64)
		to, _ := strconv.ParseInt(q.Get("endTime"), 10, 64)
		limit, _ := strconv.Atoi(q.Get("limit"))
		mu.Lock()
		requests++
		inFlight++
		most = max(most, inFlight)
		fail := failFrom >= 0 && from >= failFrom
		mu.Unlock()
		defer func() { mu.Lock(); inFlight--; mu.Unlock() }()
		time.Sleep(20 * time.Millisecond)
		if fail {
			http.Error(w, `{"code":-1003,"msg":"too many requests"}`, http.StatusTooManyRequests)
			return
		}
		step := int64(5 * 60 * 1000)
		var rows []string
		for ts := (from + step - 1) / step * step; ts <= to && len(rows) < limit; ts += step {
			rows = append(rows, fmt.Sprintf(`[%d,"1","2","0.5","1.5","10",%d,"0",1,"0","0","0"]`, ts, ts+step-1))
		}
		w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
	}))
	defer srv.Close()

	b := NewBinance(srv.Client())
	b.base = srv.URL
	start := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	end := start.Add(3500 * 5 * time.Minute)
	cs, err := b.Candles(context.Background(), "SOLUSDT", Min5, start, end)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 3500 || !cs[0].Time.Equal(start) {
		t.Fatalf("%d bar, ilki %v", len(cs), cs[0].Time)
	}
	for i := 1; i < len(cs); i++ {
		if d := cs[i].Time.Sub(cs[i-1].Time); d != 5*time.Minute {
			t.Fatalf("%s ile %s arası %s", cs[i-1].Time, cs[i].Time, d)
		}
	}
	if requests != 4 || most < 2 || most > binancePagesAtOnce {
		t.Fatalf("%d istek, aynı anda en çok %d", requests, most)
	}

	// One page short of the window's start being an odd minute: still whole.
	odd := start.Add(2 * time.Minute)
	cs, err = b.Candles(context.Background(), "SOLUSDT", Min5, odd, odd.Add(2500*5*time.Minute))
	if err != nil || len(cs) != 2500 || cs[0].Time.Before(odd) {
		t.Fatalf("yuvarlak olmayan başlangıç: %d bar, %v", len(cs), err)
	}

	mu.Lock()
	failFrom = start.Add(2000 * 5 * time.Minute).UnixMilli()
	mu.Unlock()
	if _, err := b.Candles(context.Background(), "SOLUSDT", Min5, start, end); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("hatalı sayfa pencereyi düşürmedi: %v", err)
	}
}
