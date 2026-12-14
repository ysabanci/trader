// Command livebench measures the live stream under load. It starts the real
// server in a child process held to hestia's size (GOMAXPROCS=2,
// GOMEMLIMIT=450MiB), opens one event stream for each of N accounts, feeds
// the hub a steady flow of quotes and reports the server's CPU and memory and
// how late the quotes reach the pages: first all at once (every page opening
// together, as after a deploy), then with everyone sitting still, then while
// a few accounts keep switching charts and editing their watchlists, each
// about as fast as the server's write limit lets one account (1/s).
//
//	go build -o /tmp/livebench ./cmd/livebench && caffeinate -i /tmp/livebench -n 100,500,1000
//
// It sees only the Go process: nginx, TLS and Cloudflare in front of it, and
// hestia's slower cores, are not in the numbers. Compare runs with each other,
// not with the server. Keep a laptop awake (caffeinate on macOS): a sleep in
// the middle of a run shows up as a quote minutes late.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"trader/internal/auth"
	"trader/internal/feed"
	"trader/internal/live"
	"trader/internal/market"
	"trader/internal/server"
	"trader/internal/store"
	"trader/web"
)

// popular is what every account watches: the starting watchlist. Everyone's
// pages want these, so each of their quotes reaches every stream.
var popular = []string{
	"binance:BTCUSDT", "binance:ETHUSDT", "binance:SOLUSDT",
	"yahoo:EURUSD=X", "yahoo:GBPUSD=X", "yahoo:USDJPY=X",
	"yahoo:AUDUSD=X", "yahoo:USDCAD=X", "yahoo:USDCHF=X", "yahoo:USDTRY=X",
	"binancef:XAUUSDT", "binancef:XAGUSDT", "binancef:CLUSDT",
	"hl:SP500", "hl:XYZ100",
}

const (
	poolSize = 200 // symbols only a few accounts watch
	ownPool  = 5   // of them, each account's own
)

func poolSymbol(i int) string { return fmt.Sprintf("binance:P%dUSDT", i) }

func main() {
	log.SetFlags(0)
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		serve(os.Args[2:])
		return
	}
	bench()
}

/* ── the server under test (child process) ─────────────────────────────── */

func serve(args []string) {
	fl := flag.NewFlagSet("serve", flag.ExitOnError)
	n := fl.Int("n", 100, "accounts, one stream each")
	rate := fl.Float64("rate", 50, "quotes published per second")
	addr := fl.String("addr", "127.0.0.1:18900", "address the server listens on")
	statsAddr := fl.String("stats", "127.0.0.1:18901", "address of the stats endpoint")
	dir := fl.String("dir", "", "working directory (database, tokens)")
	fl.Parse(args)

	st, err := store.Open(filepath.Join(*dir, "trader.db"))
	if err != nil {
		log.Fatal(err)
	}
	now := time.Now()
	tokens, err := os.Create(filepath.Join(*dir, "tokens"))
	if err != nil {
		log.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range *n {
		u, err := st.CreateUser(fmt.Sprintf("u%d@bench.invalid", i), "-", now)
		if err != nil {
			log.Fatal(err)
		}
		syms := slices.Clone(popular)
		for range ownPool {
			syms = append(syms, poolSymbol(rng.IntN(poolSize)))
		}
		for _, s := range syms {
			if err := st.AddWatch(u.Owner(), s); err != nil {
				log.Fatal(err)
			}
		}
		tok, hash, err := auth.NewSessionToken()
		if err != nil {
			log.Fatal(err)
		}
		if err := st.CreateSession(store.Session{Hash: hash, UserID: u.ID, Created: now, LastSeen: now,
			Expires: now.Add(24 * time.Hour), IP: "127.0.0.1", Agent: "livebench"}); err != nil {
			log.Fatal(err)
		}
		fmt.Fprintln(tokens, tok)
	}
	tokens.Close()

	assets, err := fs.Sub(web.Assets, ".")
	if err != nil {
		log.Fatal(err)
	}
	fd := feed.New(market.NewSyntheticRegistry(), st)
	srv := server.New(fd, st, assets, *addr)
	srv.EnableSessions(nil)
	hub := live.NewHub()
	mgr := live.NewManager(hub, fd)
	// Never run: the collectors stay off and the quotes below are the only
	// ones. The manager is there for the charts the pages open.
	mgr.PollOnly(time.Hour)
	srv.Attach(hub, mgr, nil)
	srv.Resubscribe()

	go publish(hub, *rate)
	go statsServer(*statsAddr, hub)
	hs := &http.Server{Addr: *addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(hs.ListenAndServe())
}

// publish feeds the hub: two quotes in five are of the popular symbols, the
// rest of the pool. Received is stamped by the hub, which is what the
// latency is measured from.
func publish(hub *live.Hub, rate float64) {
	tick := time.NewTicker(time.Duration(float64(time.Second) / rate))
	defer tick.Stop()
	rng := rand.New(rand.NewPCG(3, 4))
	price := 100.0
	for i := 0; ; i++ {
		<-tick.C
		sym := poolSymbol(rng.IntN(poolSize))
		if i%5 < 2 {
			sym = popular[i%len(popular)]
		}
		price += rng.Float64() - 0.5
		hub.PublishQuote(live.Quote{Symbol: sym, Price: price, Open: 100, High: 110, Low: 90,
			PrevClose: 99, Volume: 1234.5, Bid: price - 0.01, Ask: price + 0.01, Time: time.Now().UTC()})
	}
}

type stats struct {
	CPU           time.Duration `json:"cpu"`    // user + system since start
	MaxRSS        int64         `json:"maxRss"` // bytes
	GoTotal       uint64        `json:"goTotal"`
	Goroutines    int           `json:"goroutines"`
	InterestReads int64         `json:"interestReads"`
	Subscribers   int           `json:"subscribers"`
}

func statsServer(addr string, hub *live.Hub) {
	sample := []metrics.Sample{{Name: "/memory/classes/total:bytes"}}
	http.HandleFunc("/stats", func(w http.ResponseWriter, _ *http.Request) {
		var ru syscall.Rusage
		syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
		rss := ru.Maxrss
		if runtime.GOOS == "linux" {
			rss *= 1024 // kilobytes there, bytes on macOS
		}
		metrics.Read(sample)
		json.NewEncoder(w).Encode(stats{
			CPU:           time.Duration(ru.Utime.Nano() + ru.Stime.Nano()),
			MaxRSS:        rss,
			GoTotal:       sample[0].Value.Uint64(),
			Goroutines:    runtime.NumGoroutine(),
			InterestReads: server.InterestReads(),
			Subscribers:   hub.Subscribers(),
		})
	})
	log.Fatal(http.ListenAndServe(addr, nil))
}

/* ── the load (parent process) ─────────────────────────────────────────── */

type config struct {
	rate      float64
	steady    time.Duration
	churn     time.Duration
	churners  int           // accounts at work during churn
	every     time.Duration // between one churner's changes
	gzip      bool
	procs     string
	memLimit  string
	dialLimit int
}

func bench() {
	ns := flag.String("n", "100,500,1000", "stream counts to run, comma separated")
	var c config
	flag.Float64Var(&c.rate, "rate", 50, "quotes published per second")
	flag.DurationVar(&c.steady, "steady", 20*time.Second, "how long everyone sits still")
	flag.DurationVar(&c.churn, "churn", 20*time.Second, "how long the churners keep changing things")
	flag.IntVar(&c.churners, "churners", 10, "accounts switching charts and editing watchlists during churn")
	flag.DurationVar(&c.every, "every", 1500*time.Millisecond, "between one churner's changes; every fifth is a watchlist edit")
	flag.BoolVar(&c.gzip, "gzip", true, "ask for gzip, as browsers do")
	flag.StringVar(&c.procs, "procs", "2", "GOMAXPROCS of the server")
	flag.StringVar(&c.memLimit, "memlimit", "450MiB", "GOMEMLIMIT of the server")
	flag.IntVar(&c.dialLimit, "dial", 100, "streams opened at once (the listen backlog is small on macOS)")
	flag.Parse()

	fmt.Printf("hız %.0f quote/s · GOMAXPROCS=%s GOMEMLIMIT=%s · gzip=%v · çalkalama: %d hesap, her biri %v'de bir değişiklik (beşte biri liste)\n\n",
		c.rate, c.procs, c.memLimit, c.gzip, c.churners, c.every)
	fmt.Println("| akış | faz | CPU (% çekirdek) | RSS (MB) | gecikme p50 / p99 / en çok (ms) | teslim olay/s | DB ilgi okuma/s | istek p99 (ms) |")
	fmt.Println("|---|---|---|---|---|---|---|---|")
	for _, s := range strings.Split(*ns, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			log.Fatal(err)
		}
		if err := runOne(n, c); err != nil {
			log.Fatalf("%d akış: %v", n, err)
		}
	}
}

func freeAddr() string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func runOne(n int, c config) error {
	dir, err := os.MkdirTemp("", "livebench-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	addr, statsAddr := freeAddr(), freeAddr()
	logf, err := os.Create(filepath.Join(dir, "server.log"))
	if err != nil {
		return err
	}
	defer logf.Close()
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "serve", "-n", strconv.Itoa(n), "-rate", fmt.Sprint(c.rate),
		"-addr", addr, "-stats", statsAddr, "-dir", dir)
	cmd.Env = append(os.Environ(), "GOMAXPROCS="+c.procs, "GOMEMLIMIT="+c.memLimit)
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		cmd.Process.Signal(syscall.SIGTERM)
		cmd.Wait()
	}()

	ready := time.Now().Add(5 * time.Minute) // seeding a thousand accounts takes a while
	for {
		if _, err := readStats(statsAddr); err == nil {
			if conn, err := net.Dial("tcp", addr); err == nil {
				conn.Close()
				break
			}
		}
		if time.Now().After(ready) {
			out, _ := os.ReadFile(filepath.Join(dir, "server.log"))
			return fmt.Errorf("sunucu açılmadı: %s", out)
		}
		time.Sleep(200 * time.Millisecond)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "tokens"))
	if err != nil {
		return err
	}
	tokens := strings.Fields(string(raw))

	client := &http.Client{Transport: &http.Transport{
		MaxIdleConnsPerHost: n + 16,
		DisableCompression:  true, // gzip is asked for and inflated by hand, as a browser's stream is
		ForceAttemptHTTP2:   false,
	}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Every page opens at once.
	rec := &recorder{}
	streams := make([]*stream, n)
	var opened sync.WaitGroup
	sem := make(chan struct{}, c.dialLimit)
	start := time.Now()
	var openErr atomic.Value
	for i := range n {
		streams[i] = &stream{id: i, rec: rec}
		opened.Add(1)
		go func(s *stream, tok string) {
			sem <- struct{}{}
			err := s.open(ctx, client, addr, tok, c.gzip, &opened)
			<-sem
			if err != nil {
				openErr.Store(err)
				opened.Done()
			}
		}(streams[i], tokens[i])
	}
	opened.Wait()
	if err, _ := openErr.Load().(error); err != nil {
		return err
	}
	connect := time.Since(start)
	fmt.Printf("| %d | hepsi birden bağlanıyor | | | son anlık durum %.2f sn'de | | | |\n", n, connect.Seconds())

	time.Sleep(3 * time.Second) // let the opening settle

	row := func(phase string, others func(int) bool, work func(stop <-chan struct{}) []time.Duration) error {
		s0, err := readStats(statsAddr)
		if err != nil {
			return err
		}
		rec.start(others)
		t0 := time.Now()
		stop := make(chan struct{})
		var reqs []time.Duration
		var wg sync.WaitGroup
		if work != nil {
			wg.Add(1)
			go func() { defer wg.Done(); reqs = work(stop) }()
		}
		d := c.steady
		if work != nil {
			d = c.churn
		}
		time.Sleep(d)
		close(stop)
		wg.Wait()
		lat, events := rec.stop()
		wall := time.Since(t0)
		s1, err := readStats(statsAddr)
		if err != nil {
			return err
		}
		rss := currentRSS(cmd.Process.Pid)
		cpu := float64(s1.CPU-s0.CPU) / float64(wall) * 100
		reads := float64(s1.InterestReads-s0.InterestReads) / wall.Seconds()
		req := "—"
		if len(reqs) > 0 {
			req = fmt.Sprintf("%.1f", ms(pct(reqs, 0.99)))
		}
		fmt.Printf("| %d | %s | %.0f | %.0f | %.1f / %.1f / %.1f | %.0f | %.1f | %s |\n", n, phase, cpu, rss,
			ms(pct(lat, 0.5)), ms(pct(lat, 0.99)), ms(pct(lat, 1)), float64(events)/wall.Seconds(), reads, req)
		return nil
	}

	all := func(int) bool { return true }
	if err := row("herkes duruyor", all, nil); err != nil {
		return err
	}
	k := min(c.churners, n)
	others := func(id int) bool { return id >= k }
	phase := fmt.Sprintf("%d hesap grafik ve liste değiştiriyor", k)
	return row(phase, others, func(stop <-chan struct{}) []time.Duration {
		return churn(ctx, client, addr, tokens[:k], c.every, stop)
	})
}

// churn is a few accounts at work, each making a change every so often: four
// times in five it switches between two charts, the fifth it adds or removes
// a symbol on its watchlist. Their starts are spread over one interval. It
// returns how long each request took.
func churn(ctx context.Context, client *http.Client, addr string, tokens []string, every time.Duration, stop <-chan struct{}) []time.Duration {
	var mu sync.Mutex
	var took []time.Duration
	do := func(tok, method, path, body string) {
		req, _ := http.NewRequestWithContext(ctx, method, "http://"+addr+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "trader_session", Value: tok})
		t := time.Now()
		resp, err := client.Do(req)
		if err != nil {
			return
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			log.Printf("%s %s: %d", method, path, resp.StatusCode)
		}
		mu.Lock()
		took = append(took, time.Since(t))
		mu.Unlock()
	}
	var wg sync.WaitGroup
	for k, tok := range tokens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case <-stop:
				return
			case <-time.After(every * time.Duration(k) / time.Duration(len(tokens))):
			}
			tick := time.NewTicker(every)
			defer tick.Stop()
			added := false
			for i := 0; ; i++ {
				switch {
				case i%5 != 4:
					do(tok, "POST", "/api/chart/active", fmt.Sprintf(`{"symbol":%q,"interval":"15m"}`, poolSymbol(i%2)))
				case !added:
					do(tok, "POST", "/api/watchlist", `{"symbol":"binance:BENCHUSDT"}`)
					added = true
				default:
					do(tok, "DELETE", "/api/watchlist?symbol=binance:BENCHUSDT", "")
					added = false
				}
				select {
				case <-stop:
					return
				case <-tick.C:
				}
			}
		}()
	}
	wg.Wait()
	return took
}

// stream is one page's event stream.
type stream struct {
	id  int
	rec *recorder
}

func (s *stream) open(ctx context.Context, client *http.Client, addr, tok string, gz bool, opened *sync.WaitGroup) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+addr+"/api/live", nil)
	req.AddCookie(&http.Cookie{Name: "trader_session", Value: tok})
	if gz {
		req.Header.Set("Accept-Encoding", "gzip")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return fmt.Errorf("akış %d: %s", s.id, resp.Status)
	}
	var body io.Reader = resp.Body
	if resp.Header.Get("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(resp.Body)
		if err != nil {
			resp.Body.Close()
			return err
		}
		body = zr
	}
	go func() {
		defer resp.Body.Close()
		rd := bufio.NewReaderSize(body, 64<<10)
		first := true
		defer func() {
			if first { // ended before its first event: not waited for forever
				opened.Done()
			}
		}()
		var ev struct {
			Type string `json:"type"`
			Data struct {
				Received time.Time `json:"received"`
			} `json:"data"`
		}
		for {
			line, err := rd.ReadSlice('\n')
			if err != nil {
				return
			}
			payload, ok := bytes.CutPrefix(line, []byte("data: "))
			if !ok {
				continue
			}
			ev.Type, ev.Data.Received = "", time.Time{}
			if json.Unmarshal(payload, &ev) != nil {
				continue
			}
			if first {
				first = false
				opened.Done()
			}
			if ev.Type == "quote" {
				s.rec.add(s.id, time.Since(ev.Data.Received))
			}
		}
	}()
	return nil
}

// recorder collects quote latencies while a phase runs.
type recorder struct {
	mu     sync.Mutex
	on     bool
	count  func(int) bool
	lat    []time.Duration
	events int
}

func (r *recorder) start(count func(int) bool) {
	r.mu.Lock()
	r.on, r.count, r.lat, r.events = true, count, r.lat[:0], 0
	r.mu.Unlock()
}

func (r *recorder) stop() ([]time.Duration, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.on = false
	return slices.Clone(r.lat), r.events
}

func (r *recorder) add(id int, d time.Duration) {
	r.mu.Lock()
	if r.on && r.count(id) {
		r.lat = append(r.lat, d)
		r.events++
	}
	r.mu.Unlock()
}

func readStats(addr string) (stats, error) {
	var s stats
	resp, err := http.Get("http://" + addr + "/stats")
	if err != nil {
		return s, err
	}
	defer resp.Body.Close()
	return s, json.NewDecoder(resp.Body).Decode(&s)
}

// currentRSS asks ps, which both macOS and Linux have, in MB.
func currentRSS(pid int) float64 {
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0
	}
	kb, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	return kb / 1024
}

func pct(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	slices.Sort(d)
	i := int(p * float64(len(d)-1))
	return d[i]
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
