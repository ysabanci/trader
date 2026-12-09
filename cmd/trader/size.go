package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"trader/internal/health"
)

// sizeLimits are where the server says it is filling up. Zero turns a limit off.
type sizeLimits struct {
	dbBytes int64   // the database with its write-ahead log
	diskPct float64 // the disk the database sits on, how full
}

const (
	sizeEvery  = time.Hour      // how often the sizes are read
	sizeRemind = 24 * time.Hour // how often a limit still passed is said again
)

// watchSize warns when the database outgrows its limit or the disk under it
// fills past its own, then once a day while that lasts. Nothing is deleted:
// old candles are not all alike — Binance's can be downloaded again, Yahoo's
// 1-minute bars only for about 30 days — so what to prune is decided with the
// figures in hand (decided 2026-12-05). Without Telegram it only logs.
func watchSize(ctx context.Context, dbPath string, lim sizeLimits, notify func(string), board *health.Board) {
	var last time.Time
	check := func() {
		db := fileSize(dbPath) + fileSize(dbPath+"-wal")
		disk, err := diskUsedPct(filepath.Dir(dbPath))
		if err != nil {
			log.Printf("disk doluluğu okunamadı: %v", err)
			board.Fail(healthDisk, fmt.Errorf("disk doluluğu okunamadı: %w", err))
		}
		msg := sizeWarning(db, disk, lim)
		switch {
		case err != nil:
		case msg != "":
			board.Warn(healthDisk, strings.TrimSuffix(strings.TrimPrefix(msg, "⚠️ Sunucu: "), " · hiçbir şey silinmedi"))
		default:
			board.OK(healthDisk, fmt.Sprintf("veritabanı %d MB · disk %%%.0f dolu", db>>20, disk))
		}
		if msg == "" {
			last = time.Time{}
			return
		}
		if !last.IsZero() && time.Since(last) < sizeRemind {
			return
		}
		last = time.Now()
		log.Print(msg)
		if notify != nil {
			notify(msg)
		}
	}
	check()
	t := time.NewTicker(sizeEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			check()
		}
	}
}

// sizeWarning is the message for the sizes read, or "" when every limit
// holds: one line, as the other Telegram messages are.
func sizeWarning(dbBytes int64, diskPct float64, lim sizeLimits) string {
	var over []string
	if lim.dbBytes > 0 && dbBytes > lim.dbBytes {
		over = append(over, fmt.Sprintf("veritabanı %d MB (sınır %d MB)", dbBytes>>20, lim.dbBytes>>20))
	}
	if lim.diskPct > 0 && diskPct > lim.diskPct {
		over = append(over, fmt.Sprintf("disk %%%.0f dolu (sınır %%%.0f)", diskPct, lim.diskPct))
	}
	switch len(over) {
	case 0:
		return ""
	case 1:
		return "⚠️ Sunucu: " + over[0] + " · hiçbir şey silinmedi"
	}
	return "⚠️ Sunucu: " + over[0] + ", " + over[1] + " · hiçbir şey silinmedi"
}

func fileSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return fi.Size()
}

// diskUsedPct is how full the file system holding dir is, as df counts it:
// the space only root may still use counts as used.
func diskUsedPct(dir string) (float64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	total := uint64(st.Blocks) * uint64(st.Bsize)
	free := uint64(st.Bavail) * uint64(st.Bsize)
	if total == 0 {
		return 0, fmt.Errorf("%s: boyut 0", dir)
	}
	return float64(total-free) / float64(total) * 100, nil
}
