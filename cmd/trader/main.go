// Command trader runs the local market-data, backtest and portfolio service.
//
// It reads public market data and keeps a manual trade ledger; it never sends
// orders and holds no exchange credentials.
package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	"trader/internal/alerts"
	"trader/internal/calendar"
	"trader/internal/demo"

	// Prop firm rules are anchored to a named zone — a daily limit resets at
	// midnight in Prague, not in UTC — and time.LoadLocation reads the host's
	// zoneinfo, which a minimal container image does not ship. Embedding the
	// database makes the binary answer the same way everywhere it runs.
	_ "time/tzdata"

	"trader/internal/feed"
	"trader/internal/health"
	"trader/internal/ictalert"
	"trader/internal/level"
	"trader/internal/liqmap"
	"trader/internal/live"
	"trader/internal/mail"
	"trader/internal/market"
	"trader/internal/news"
	"trader/internal/notify"
	"trader/internal/propwatch"
	"trader/internal/server"
	"trader/internal/store"
	"trader/web"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "user" {
		os.Exit(runUser(os.Args[2:]))
	}
	var cfg config
	flag.StringVar(&cfg.addr, "addr", "127.0.0.1:8711", "listen address")
	flag.StringVar(&cfg.db, "db", defaultDB(), "SQLite database path")
	// Backups run inside the process because it is the process that owns the
	// database. Under DynamicUser systemd hands the service a uid of its own,
	// and an outside job copying the file as root would leave root-owned -wal
	// and -shm sidecars behind that the service can no longer write.
	flag.StringVar(&cfg.backupDir, "backup-dir", "", "directory for automatic backups (default: backups/ next to the database)")
	flag.DurationVar(&cfg.backupEvery, "backup-every", 24*time.Hour, "how often to back up; 0 turns backups off")
	flag.Int64Var(&cfg.warnDBMB, "warn-db-mb", 500, "warn on Telegram once the database passes this many MB; 0 turns it off")
	flag.Float64Var(&cfg.warnDiskPct, "warn-disk-pct", 80, "warn on Telegram once the disk is this full, in percent; 0 turns it off")
	flag.BoolVar(&cfg.guest, "guest", true, "let visitors try the panel from the sign-in page: an empty account of their own, or a read-only sample")
	flag.IntVar(&cfg.backupKeep, "backup-keep", 7, "how many backups to keep; 0 keeps every one")
	// The browser suites (e2e/run.sh) run on made-up prices and a calendar of
	// their own, so what they check does not depend on the day's market or on
	// the providers answering.
	markets := flag.String("markets", "live", "where prices come from: live, or synthetic (made up, for the browser tests)")
	flag.StringVar(&cfg.propPages, "prop-pages", "", "read the prop firms' pages from this address instead of their own (for tests)")
	flag.StringVar(&cfg.calendarURL, "calendar-url", "", "economic calendar feed (default: ForexFactory's week)")
	flag.Parse()
	switch *markets {
	case "live":
	case "synthetic":
		cfg.markets, cfg.pollOnly = market.NewSyntheticRegistry(), true
	default:
		log.Fatalf("-markets: %q bilinmiyor (live ya da synthetic)", *markets)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg); err != nil {
		log.Fatal(err)
	}
}

// config is what the flags set, and what the start-up test sets instead.
type config struct {
	addr, db, backupDir string
	backupEvery         time.Duration
	backupKeep          int
	guest               bool
	warnDBMB            int64
	warnDiskPct         float64

	// Left zero in production. -markets synthetic and the tests fill them so
	// that nothing started reaches the internet.
	markets     *market.Registry  // nil: the real providers
	pollOnly    bool              // poll every price from markets, Binance's too
	calendarURL string            // "": calendar.FeedURL
	propPages   string            // "": the firms' own sites
	ready       func(addr string) // told the listening address once serving
}

// run opens the database, wires every part of the service, serves until
// parent ends and then shuts down. A failure to start is returned; one while
// shutting down is only logged, as it always was.
func run(parent context.Context, cfg config) error {
	if err := os.MkdirAll(filepath.Dir(cfg.db), 0o755); err != nil {
		return fmt.Errorf("veri dizini oluşturulamadı: %w", err)
	}
	st, err := store.Open(cfg.db)
	if err != nil {
		return fmt.Errorf("veritabanı açılamadı: %w", err)
	}
	defer st.Close()
	// Visitors' passing accounts end with the run that let them in.
	if err := st.ClearGuests(); err != nil {
		return fmt.Errorf("ziyaretçilerin kayıtları silinemedi: %w", err)
	}

	assets, err := fs.Sub(web.Assets, ".")
	if err != nil {
		return fmt.Errorf("panel varlıkları yüklenemedi: %w", err)
	}

	reg := cfg.markets
	if reg == nil {
		reg = market.NewRegistry()
	}
	warmCtx, cancelWarm := context.WithTimeout(parent, 20*time.Second)
	reg.Warm(warmCtx)
	cancelWarm()

	// Rows written before accounts existed have no owner; hand them to the
	// configured account rather than leaving them unreachable.
	if err := st.ClaimUnowned(server.LegacyOwner); err != nil {
		return fmt.Errorf("mevcut kayıtlar devredilemedi: %w", err)
	}

	fd := feed.New(reg, st)
	// Gold is drawn from a contract and brought to spot. The synthetic markets'
	// gold stands where it stands.
	var levels *level.Levels
	if cfg.markets == nil {
		levels = level.New()
		if err := levels.Load(st); err != nil {
			return fmt.Errorf("altının seviyeleri okunamadı: %w", err)
		}
		fd.Level = levels
	}
	srv := server.New(fd, st, assets, cfg.addr)
	// The administrator's Sistem page: each part reports how it last fared
	// to the board. Its lines are named here, in the page's order; a part
	// not set up on this server says so instead of staying unknown.
	board := health.New()
	board.Define(healthBackup, health.GroupServer, "Yerel yedek", cfg.backupEvery*3/2)
	board.Define(healthDisk, health.GroupServer, "Disk ve veritabanı", 3*sizeEvery)
	board.Define(live.PollerHealthKey, health.GroupData, "Fiyat okuyucu (Yahoo · Hyperliquid)", 10*time.Minute)
	board.Define(notify.HealthKey, health.GroupNotify, "Telegram", 0)
	board.Define(mail.HealthKey, health.GroupNotify, "E-posta", 0)
	board.Define(server.PushHealthKey, health.GroupNotify, "Tarayıcı bildirimi (push)", 0)
	if cfg.backupEvery <= 0 {
		board.Off(healthBackup, "kapalı (--backup-every 0)")
	}
	srv.SetHealth(board)
	// The off-site backup runs as root, apart from the service, and leaves
	// its result next to the database.
	srv.SetOffsite(filepath.Dir(cfg.db))

	// Sign-in is always on; there is no mode that serves the panel without it.
	// The service listens on loopback behind nginx, so "only reachable
	// locally" is not a protection here: everything arrives from 127.0.0.1.
	ctx, stopCollectors := context.WithCancel(parent)
	defer stopCollectors()
	// The outbox in the database: a message that meets a dropped connection,
	// a rate limit or a restart goes out later instead of being lost.
	tg := notify.FromEnv(ctx, st.Outbox())
	if tg == nil {
		board.Off(notify.HealthKey, "TRADER_TELEGRAM_TOKEN yok")
	}
	tg.SetHealth(board) // a nil tg keeps nothing
	srv.SetTelegram(tg)
	srv.EnableSessions(tg.For(notify.KindSecurity)) // a nil tg's Sender sends nothing
	// Notifications to the browsers people turn them on in. Without them
	// the panel still runs: Telegram and the open page are untouched.
	if err := srv.EnablePush(); err != nil {
		log.Printf("push: bildirim anahtarı yüklenemedi, tarayıcı bildirimleri kapalı: %v", err)
		board.Off(server.PushHealthKey, "bildirim anahtarı yüklenemedi")
	}
	// Links in mails point at TRADER_PUBLIC_URL; the fallback only suits a
	// local run, where the panel is reached on the listen address itself.
	mc := mail.FromEnv(ctx, "http://"+cfg.addr)
	if mc.Queue != nil { // a nil *Queue in the interface would not compare equal to nil
		mc.Queue.SetHealth(board)
		srv.SetMail(mc.Queue, mc.PublicURL)
	} else {
		board.Off(mail.HealthKey, "TRADER_RESEND_KEY yok")
	}

	// Collectors run for the life of the process and stop with it.

	hub := live.NewHub()
	manager := live.NewManager(hub, fd)
	manager.SetHealth(board)
	manager.SetLevels(levels)
	if cfg.pollOnly {
		// In place of Binance's stream, which ticks every second: prices and
		// the forming bars are read every two seconds from markets, which costs
		// nothing when they are synthetic.
		manager.PollOnly(2 * time.Second)
		fd.TailFresh = 2 * time.Second
	}
	newsCollector := news.New(st)
	newsCollector.Health = board
	newsCollector.OnNew = func(added int) {
		hub.Publish(live.Event{Type: "news", Data: map[string]any{"added": added}})
	}
	srv.Attach(hub, manager, newsCollector)
	// Each account's messages go where it reads them (srv.Tell): Telegram —
	// the administrator's through the service's chats, anyone else's to the
	// chat they linked — and the browsers it turned notifications on in.
	alertEngine := alerts.New(st, hub, srv, srv.SweepLevels, srv.AlertBars)
	srv.SetAlerts(alertEngine)
	demoEngine := demo.New(st, hub, srv.DemoValue)
	srv.SetDemo(demoEngine)
	demoEngine.ReadBars(srv.AlertBars)
	srv.Resubscribe()

	// The economic calendar is the same for everyone; what each account
	// watches, and the warning ahead of it, is per account.
	cal := calendar.New(st)
	if cfg.calendarURL != "" {
		cal.URL = cfg.calendarURL
	}
	cal.OnUpdate = func() {
		hub.Publish(live.Event{Type: "calendar", Data: map[string]any{"updated": time.Now().UTC()}})
	}
	srv.SetCalendar(cal)
	newsWarner := calendar.NewWarner(st, srv, srv.NotifyOwners)

	// ICT events go to each account as it chose them (the administrator's
	// default: BTC on 1h and 4h), wherever its messages reach — the watch
	// follows only the accounts something reaches (ICTSubs). BTC's estimated
	// liquidation zones go to the administrator's Telegram; with no Telegram
	// there is nowhere to tell them.
	ictWatch := ictalert.NewMulti(fd.Candles, srv.ICTSubs, func(owner, text string) {
		srv.Tell(owner, notify.KindICT, text)
	})
	go ictWatch.Run(ctx)
	if tg != nil {
		liqWatch := liqmap.New("BTCUSDT", liqmap.Binance{Client: &http.Client{Timeout: 30 * time.Second}},
			tg.For(notify.KindLiq).Notify)
		go liqWatch.Run(ctx)
	}

	if levels != nil {
		go levels.Run(ctx, func(ctx context.Context, from, to time.Time) ([]market.Candle, error) {
			return fd.Raw(ctx, level.Gold, market.Min15, from, to)
		}, st)
	}
	go manager.Run(ctx)
	go alertEngine.Run(ctx)
	go demoEngine.Run(ctx)
	go cal.Run(ctx)
	go newsWarner.Run(ctx)
	go srv.ListenTelegram(ctx)
	go srv.RunWeekly(ctx)
	go newsCollector.Run(ctx, 5*time.Minute)
	go srv.RunAuthHousekeeping(ctx)
	if cfg.guest {
		go srv.RunGuest(ctx)
	}
	var system func(string)
	if tg != nil {
		system = tg.For(notify.KindSystem).Notify
	}
	go watchSize(ctx, cfg.db, sizeLimits{dbBytes: cfg.warnDBMB << 20, diskPct: cfg.warnDiskPct}, system, board)
	// The prop firms' pages, once a day, against the programmes the panel
	// offers. What changed goes to the same chat, and waits on the Sistem page.
	rules, err := propwatch.New(st)
	if err != nil {
		return fmt.Errorf("prop kuralları yüklenemedi: %w", err)
	}
	rules.Notify = system
	if cfg.propPages != "" {
		rules.Mirror, rules.Pause = cfg.propPages, 10*time.Millisecond
	}
	srv.SetPropWatch(rules)
	go rules.Run(ctx)
	// A line of the Sistem page that keeps failing, and its recovery, go to
	// the same chat as the size warnings; with no Telegram, nowhere.
	go srv.RunHealthAlerts(ctx, system)
	go func() {
		sock := filepath.Join(filepath.Dir(cfg.db), "admin.sock")
		if err := srv.ServeAdmin(ctx, sock); err != nil {
			log.Printf("hesap yönetimi soketi açılamadı: %v", err)
		}
	}()

	if cfg.backupEvery > 0 {
		dir := cfg.backupDir
		if dir == "" {
			dir = filepath.Join(filepath.Dir(cfg.db), "backups")
		}
		go runBackups(ctx, st, dir, cfg.backupEvery, cfg.backupKeep, board)
	}

	hs := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// No WriteTimeout: it would cut the live event stream mid-session. Each
		// handler bounds its own work with a request context instead, which also
		// cancels the work rather than merely hanging up on it.
		IdleTimeout: 120 * time.Second,
	}

	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return fmt.Errorf("sunucu hatası: %w", err)
	}
	served := make(chan error, 1)
	go func() {
		log.Printf("trader hazır: http://%s  (db: %s)", ln.Addr(), cfg.db)
		served <- hs.Serve(ln)
	}()
	if cfg.ready != nil {
		cfg.ready(ln.Addr().String())
	}

	select {
	case err := <-served:
		return fmt.Errorf("sunucu hatası: %w", err)
	case <-parent.Done():
	}
	log.Println("kapatılıyor…")
	// Stop the collectors and end the open event streams first. An SSE request
	// never completes on its own, so Shutdown would otherwise wait for it until
	// the timeout expired every single time.
	stopCollectors()
	hub.Close()

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := hs.Shutdown(shutCtx); err != nil {
		log.Printf("kapatma hatası: %v", err)
	}
	return nil
}

// Keys of the lines this file reports on the Sistem page.
const (
	healthBackup = "backup"
	healthDisk   = "disk"
)

// runBackups takes a backup now and then every interval until ctx ends.
//
// The first one runs at start-up rather than after a full interval: a service
// that is restarted often would otherwise never reach the tick, and a backup
// setting that has been quietly producing nothing for weeks is worse than none
// at all, because it is believed. Failures are logged and the loop continues —
// a disk that is full today may not be tomorrow, and the panel itself keeps
// working either way.
func runBackups(ctx context.Context, st *store.Store, dir string, every time.Duration, keep int, board *health.Board) {
	run := func() {
		path, err := st.Backup(dir)
		if err != nil {
			log.Printf("yedek alınamadı: %v", err)
			board.Fail(healthBackup, err)
			return
		}
		size := ""
		if fi, err := os.Stat(path); err == nil {
			size = fmt.Sprintf(" (%.1f MB)", float64(fi.Size())/(1<<20))
		}
		log.Printf("yedek alındı: %s%s", path, size)
		board.OK(healthBackup, filepath.Base(path)+size)
		if err := st.PruneBackups(dir, keep); err != nil {
			log.Printf("eski yedekler temizlenemedi: %v", err)
			board.Warn(healthBackup, "eski yedekler temizlenemedi: "+err.Error())
		}
	}

	run()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

func defaultDB() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "trader.db"
	}
	return filepath.Join(home, ".trader", "trader.db")
}
