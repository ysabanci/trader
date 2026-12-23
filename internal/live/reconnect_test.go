package live

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// The wait before dialling again grows while a connection cannot be had, and
// starts over once one has held: a stream cut once a day is back at once,
// however many days it has been.
func TestAConnectionThatHeldIsDialledAtOnce(t *testing.T) {
	const first, held = 20 * time.Millisecond, 60 * time.Millisecond
	waits := func(lasts time.Duration) []time.Duration {
		var mu sync.Mutex
		var began, ended []time.Time
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			mu.Lock()
			began = append(began, time.Now())
			mu.Unlock()
			time.Sleep(lasts)
			mu.Lock()
			ended = append(ended, time.Now())
			mu.Unlock()
			c.CloseNow()
		}))
		defer srv.Close()
		b := NewBinance(NewHub())
		b.ws, b.firstWait, b.held = "ws"+strings.TrimPrefix(srv.URL, "http")+"/", first, held
		b.SetStreams([]string{"btcusdt@ticker"})
		b.wake = make(chan struct{}, 1) // the set is what the first dial takes
		ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
		defer cancel()
		b.Run(ctx)
		mu.Lock()
		defer mu.Unlock()
		var out []time.Duration
		for i := 1; i < len(began) && i <= len(ended); i++ {
			out = append(out, began[i].Sub(ended[i-1]))
		}
		return out
	}
	if got := waits(3 * held); len(got) < 3 || got[len(got)-1] > 8*first {
		t.Errorf("tutan bağlantıdan sonra beklemeler %v; hepsi kısa olmalıydı", got)
	}
	if got := waits(0); len(got) < 4 || got[len(got)-1] < 4*first {
		t.Errorf("tutmayan bağlantıda beklemeler %v; büyümeliydi", got)
	}
}
