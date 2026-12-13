package store

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestBackupCapturesUncheckpointedWrites is the reason this uses VACUUM INTO
// instead of copying the file. The write below is committed but almost
// certainly still in the -wal sidecar, since nothing has asked for a
// checkpoint. A file copy would miss it and the backup would look fine while
// quietly being out of date; the restored copy has to contain it.
func TestBackupCapturesUncheckpointedWrites(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "trader.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.PutDrawing("", "", Drawing{
		ID: "d1", Symbol: "binance:BTCUSDT", Interval: "15m", Tool: "trend", Data: []byte(`{}`),
	}); err != nil {
		t.Fatal(err)
	}

	path, err := s.Backup(filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatalf("yedek alınamadı: %v", err)
	}

	// Reopen the backup as a database in its own right: a copy that cannot be
	// opened is not a backup, and neither is one that opens but is empty.
	restored, err := Open(path)
	if err != nil {
		t.Fatalf("yedek açılamadı: %v", err)
	}
	defer restored.Close()

	got, err := restored.Drawings("", "", "binance:BTCUSDT", "15m")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "d1" {
		t.Fatalf("yedekte çizim yok: %+v", got)
	}
}

// TestBackupIsATrueSnapshot checks the copy is detached from the original:
// writes made after the backup must not appear in it.
func TestBackupIsATrueSnapshot(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "trader.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.PutDrawing("", "", Drawing{
		ID: "before", Symbol: "X", Tool: "trend", Data: []byte(`{}`),
	}); err != nil {
		t.Fatal(err)
	}
	path, err := s.Backup(filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutDrawing("", "", Drawing{
		ID: "after", Symbol: "X", Tool: "trend", Data: []byte(`{}`),
	}); err != nil {
		t.Fatal(err)
	}

	restored, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	got, err := restored.Drawings("", "", "X", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "before" {
		t.Fatalf("yedek sonradan yazılanı da almış: %+v", got)
	}
}

// TestBackupsInTheSameSecondDoNotCollide covers start-up, where a backup runs
// immediately and a second one can follow within the same second. VACUUM INTO
// refuses an existing target, so without a uniquifier the second call fails.
func TestBackupsInTheSameSecondDoNotCollide(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "trader.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		p, err := s.Backup(filepath.Join(dir, "backups"))
		if err != nil {
			t.Fatalf("%d. yedek alınamadı: %v", i, err)
		}
		if seen[p] {
			t.Fatalf("aynı dosya adı iki kez üretildi: %s", p)
		}
		seen[p] = true
	}
}

// TestBackupIsPrivate: a backup holds every account's password hash and
// sessions. Written by SQLite itself it took the umask, 0644 on the server
// as under the usual 022 here (GUVENLIK.md item 8); it must be readable by
// its owner alone. A failed backup leaves no empty file behind.
func TestBackupIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix permissions")
	}
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "trader.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	p, err := s.Backup(filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("yedek izni %o, 600 olmalı", perm)
	}
	if fi.Size() == 0 {
		t.Fatal("yedek boş: VACUUM INTO önceden açılan dosyaya yazmadı")
	}

	s.Close()
	if _, err := s.Backup(filepath.Join(dir, "backups")); err == nil {
		t.Fatal("kapalı veritabanından yedek alındı")
	}
	left, _ := filepath.Glob(filepath.Join(dir, "backups", "*.db"))
	if len(left) != 1 {
		t.Fatalf("başarısız yedek dosya bıraktı: %v", left)
	}
}

// TestPruneKeepsNewestAndSparesStrangers guards the two ways a cleanup can go
// wrong: deleting the wrong end of the list, and deleting files it does not own.
func TestPruneKeepsNewestAndSparesStrangers(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "trader.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	backups := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backups, 0o750); err != nil {
		t.Fatal(err)
	}
	// Names are written directly so the timestamps are far apart and ordering
	// is unambiguous, which repeated real backups inside one second are not.
	for _, stamp := range []string{
		"20260101-000000", "20260102-000000", "20260103-000000",
		"20260104-000000", "20260105-000000",
	} {
		if err := os.WriteFile(
			filepath.Join(backups, fmt.Sprintf("trader-%s.db", stamp)), []byte("x"), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	// Something a person put here on purpose, plus another database's backup.
	for _, name := range []string{"elle-alinan-kopya.db", "baska-20260101-000000.db"} {
		if err := os.WriteFile(filepath.Join(backups, name), []byte("x"), 0o640); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.PruneBackups(backups, 2); err != nil {
		t.Fatal(err)
	}

	left := map[string]bool{}
	entries, err := os.ReadDir(backups)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		left[e.Name()] = true
	}
	for _, want := range []string{
		"trader-20260105-000000.db", // newest two survive
		"trader-20260104-000000.db",
		"elle-alinan-kopya.db", // strangers are never touched
		"baska-20260101-000000.db",
	} {
		if !left[want] {
			t.Errorf("%s silinmemeliydi", want)
		}
	}
	for _, gone := range []string{
		"trader-20260101-000000.db",
		"trader-20260102-000000.db",
		"trader-20260103-000000.db",
	} {
		if left[gone] {
			t.Errorf("%s silinmeliydi", gone)
		}
	}
}

// TestPruneKeepAllWhenZero makes the "off" setting mean off rather than
// "delete everything", which is the failure that would hurt most.
func TestPruneKeepAllWhenZero(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "trader.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	backups := filepath.Join(dir, "backups")
	if _, err := s.Backup(backups); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneBackups(backups, 0); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(backups)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("keep=0 iken yedek silinmiş: %d dosya kaldı", len(entries))
	}
}
