// Command trader runs the local market-data, backtest and portfolio service.
//
// It reads public market data and keeps a manual trade ledger; it never sends
// orders and holds no exchange credentials.
package main

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	// Prop firm rules are anchored to a named zone — a daily limit resets at
	// midnight in Prague, not in UTC — and time.LoadLocation reads the host's
	// zoneinfo, which a minimal container image does not ship. Embedding the
	// database makes the binary answer the same way everywhere it runs.
	_ "time/tzdata"

	"trader/internal/access"
	"trader/internal/feed"
	"trader/internal/live"
	"trader/internal/market"
	"trader/internal/news"
	"trader/internal/server"
	"trader/internal/store"
	"trader/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8711", "listen address")
	dbPath := flag.String("db", defaultDB(), "SQLite database path")
	// Identity. With both Access flags set the panel is multi-user and every
	// request must carry a token Cloudflare signed. With neither, it is
	// single-user and everything belongs to -user, which is how it runs locally.
	accessTeam := flag.String("access-team", "", "Cloudflare Access team domain, e.g. acme.cloudflareaccess.com")
	accessAUD := flag.String("access-aud", "", "Cloudflare Access application AUD tag")
	defaultUser := flag.String("user", "local", "account owning existing data, and the only account when Access is off")
	flag.Parse()

	if err := os.MkdirAll(filepath.Dir(*dbPath), 0o755); err != nil {
		log.Fatalf("veri dizini oluşturulamadı: %v", err)
	}
	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("veritabanı açılamadı: %v", err)
	}
	defer st.Close()

	assets, err := fs.Sub(web.Assets, ".")
	if err != nil {
		log.Fatalf("panel varlıkları yüklenemedi: %v", err)
	}

	reg := market.NewRegistry()
	warmCtx, cancelWarm := context.WithTimeout(context.Background(), 20*time.Second)
	reg.Warm(warmCtx)
	cancelWarm()

	// Rows written before accounts existed have no owner; hand them to the
	// configured account rather than leaving them unreachable.
	if err := st.ClaimUnowned(*defaultUser); err != nil {
		log.Fatalf("mevcut kayıtlar devredilemedi: %v", err)
	}

	fd := feed.New(reg, st)
	srv := server.New(fd, st, assets, *addr)

	switch {
	case *accessTeam != "" && *accessAUD != "":
		v, err := access.New(*accessTeam, *accessAUD)
		if err != nil {
			log.Fatalf("Access yapılandırması: %v", err)
		}
		srv.SetIdentity(func(r *http.Request) (string, error) {
			return v.Email(r.Context(), r)
		}, "")
		log.Printf("Cloudflare Access açık (%s): her istek doğrulanmış jeton taşımalı", *accessTeam)
	case *accessTeam != "" || *accessAUD != "":
		log.Fatalf("-access-team ve -access-aud birlikte verilmeli; biri eksikken kimlik doğrulaması kurulmaz")
	default:
		srv.SetIdentity(nil, *defaultUser)
		if !loopback(*addr) {
			log.Printf("UYARI: %s yerel arayüz dışında dinleniyor ve Access kapalı. Bu serviste "+
				"kimlik doğrulama yok; işlem defterine erişebilen herkes onu okuyabilir ve silebilir.", *addr)
		}
	}

	// Collectors run for the life of the process and stop with it.
	ctx, stopCollectors := context.WithCancel(context.Background())
	defer stopCollectors()

	hub := live.NewHub()
	manager := live.NewManager(hub, fd)
	newsCollector := news.New(st)
	newsCollector.OnNew = func(added int) {
		hub.Publish(live.Event{Type: "news", Data: map[string]any{"added": added}})
	}
	srv.Attach(hub, manager, newsCollector)
	srv.PrimeWatchlist(*defaultUser)

	go manager.Run(ctx)
	go newsCollector.Run(ctx, 5*time.Minute)

	hs := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// No WriteTimeout: it would cut the live event stream mid-session. Each
		// handler bounds its own work with a request context instead, which also
		// cancels the work rather than merely hanging up on it.
		IdleTimeout: 120 * time.Second,
	}

	go func() {
		log.Printf("trader hazır: http://%s  (db: %s)", *addr, *dbPath)
		if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("sunucu hatası: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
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
}

// loopback reports whether addr is bound to the local interface only.
func loopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	if host == "" {
		return false // an empty host means every interface
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func defaultDB() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "trader.db"
	}
	return filepath.Join(home, ".trader", "trader.db")
}
