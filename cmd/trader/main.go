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
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"trader/internal/feed"
	"trader/internal/market"
	"trader/internal/server"
	"trader/internal/store"
	"trader/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8711", "listen address")
	dbPath := flag.String("db", defaultDB(), "SQLite database path")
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
	srv := server.New(feed.New(market.NewRegistry(), st), st, assets)

	hs := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      120 * time.Second, // long backtests download data first
		IdleTimeout:       60 * time.Second,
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := hs.Shutdown(ctx); err != nil {
		log.Printf("kapatma hatası: %v", err)
	}
}

func defaultDB() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "trader.db"
	}
	return filepath.Join(home, ".trader", "trader.db")
}
