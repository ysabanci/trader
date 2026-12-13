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

	path, err := newBackupFile(dir, s.backupPrefix(), time.Now().UTC().Format(backupStamp))
	if err != nil {
		return "", err
	}
	// The filename in an INTO clause is an expression, so it binds like any
	// other value and the path never has to be pasted into the statement.
	if _, err := s.db.Exec("VACUUM INTO ?", path); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("yedek alınamadı: %w", err)
	}
	return path, nil
}

// newBackupFile makes the empty file a backup is written into and returns
// its path. VACUUM INTO writes into an empty file as well as a missing one,
// and making it first is what keeps it private: the copy holds every
// account's password hash and sessions, and a file SQLite creates itself
// takes the process's umask (0644 on the server). Made 0600 here, it is
// never readable by anyone else, not even for a moment.
//
// O_EXCL also settles the name. A second backup inside the same second is a
// real case on a fast machine at startup, so the name gets a counter rather
// than the whole run failing.
func newBackupFile(dir, base, stamp string) (string, error) {
	for i := 1; i <= 100; i++ {
		name := fmt.Sprintf("%s-%s.db", base, stamp)
		if i > 1 {
			name = fmt.Sprintf("%s-%s-%d.db", base, stamp, i)
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			return path, f.Close()
		}
		if !os.IsExist(err) {
			return "", fmt.Errorf("yedek dosyası açılamadı: %w", err)
		}
	}
	return "", fmt.Errorf("yedek adı bulunamadı: %s-%s", base, stamp)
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
