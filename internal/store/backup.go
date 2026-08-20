package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// backupStamp is the timestamp in a backup's name. It sorts the same way
// lexically as it does chronologically, so pruning can order by name alone
// rather than trusting file modification times, which a copy or a restore
// rewrites.
const backupStamp = "20060102-150405"

// Backup writes a consistent copy of the database into dir and returns its path.
//
// It uses VACUUM INTO rather than copying the file. In WAL mode the newest
// committed data lives in the -wal sidecar until a checkpoint folds it in, so a
// plain file copy of a running database silently produces a backup that is
// missing the most recent writes — or, if it catches a checkpoint in progress,
// one that does not open at all. VACUUM INTO goes through the same connection
// as every other write, so it sees exactly one committed snapshot and needs no
// pause in service.
//
// The copy is also compacted on the way out, which is why a backup is usually
// smaller than the live file.
func (s *Store) Backup(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("yedek dizini boş")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("yedek dizini oluşturulamadı: %w", err)
	}

	// VACUUM INTO refuses to overwrite, so a second backup inside the same
	// second would fail. That is a real case on a fast machine at startup, so
	// the name gets a counter rather than the whole run failing.
	base := s.backupPrefix()
	stamp := time.Now().UTC().Format(backupStamp)
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.db", base, stamp))
	for i := 2; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		}
		if i > 100 {
			return "", fmt.Errorf("yedek adı bulunamadı: %s", path)
		}
		path = filepath.Join(dir, fmt.Sprintf("%s-%s-%d.db", base, stamp, i))
	}

	// The filename in an INTO clause is an expression, so it binds like any
	// other value and the path never has to be pasted into the statement.
	if _, err := s.db.Exec("VACUUM INTO ?", path); err != nil {
		return "", fmt.Errorf("yedek alınamadı: %w", err)
	}
	return path, nil
}

// PruneBackups keeps the newest keep backups in dir and deletes the older ones.
// A keep of zero or less keeps everything.
//
// Only files this package wrote are considered. A backup directory is somewhere
// a person also drops a copy by hand before trying something risky, and a
// cleanup that removed those would destroy the very thing it was asked to
// protect.
func (s *Store) PruneBackups(dir string, keep int) error {
	if keep <= 0 {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	prefix := s.backupPrefix() + "-"
	var mine []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && strings.HasPrefix(n, prefix) && strings.HasSuffix(n, ".db") {
			mine = append(mine, n)
		}
	}
	if len(mine) <= keep {
		return nil
	}
	sort.Sort(sort.Reverse(sort.StringSlice(mine))) // newest first
	for _, n := range mine[keep:] {
		if err := os.Remove(filepath.Join(dir, n)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("eski yedek silinemedi: %w", err)
		}
	}
	return nil
}

// backupPrefix names backups after the database they came from, so two
// databases can share a directory without one pruning the other's copies.
func (s *Store) backupPrefix() string {
	base := filepath.Base(s.path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
