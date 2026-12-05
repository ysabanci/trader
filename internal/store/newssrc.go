package store

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// newsSourceSchema keys a source on (owner, name): the same feed followed by two
// people is two rows, so one of them removing it cannot take it from the other.
// The headlines it produces still land once, in the shared news table.
const newsSourceSchema = `
CREATE TABLE IF NOT EXISTS news_sources (
  owner    TEXT NOT NULL,
  name     TEXT NOT NULL,
  url      TEXT NOT NULL,
  category TEXT NOT NULL DEFAULT 'makro',
  tier     TEXT NOT NULL DEFAULT 'ajans',
  kind     TEXT NOT NULL DEFAULT '',
  enabled  INTEGER NOT NULL DEFAULT 1,
  added    INTEGER NOT NULL,
  PRIMARY KEY (owner, name)
);

-- Seeding is recorded separately from the rows it creates, so "never seeded"
-- and "seeded, then everything removed" stay different states. Without it an
-- account that deliberately cleared its feeds would find them all back on the
-- next visit.
CREATE TABLE IF NOT EXISTS news_seeded (
  owner TEXT PRIMARY KEY,
  at    INTEGER NOT NULL
);
`

// NewsSource is one feed an account follows.
type NewsSource struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Category string `json:"category"`
	Tier     string `json:"tier"`
	Kind     string `json:"kind,omitempty"`
	Enabled  bool   `json:"enabled"`
}

// ErrSourceNameTaken is returned when a name collides with one the account
// already follows.
var ErrSourceNameTaken = errors.New("bu isimde bir kaynak zaten var")

// MaxNewsSourcesPerOwner bounds one account's feeds. The server fetches every
// account's feeds on each round, so the number is what one account can make it
// download from other people's sites; the starting set is under twenty.
const MaxNewsSourcesPerOwner = 50

// ErrNewsSourcesFull is AddNewsSource's answer to a full list.
var ErrNewsSourcesFull = fmt.Errorf("en fazla %d haber kaynağı eklenebilir; önce birini silin", MaxNewsSourcesPerOwner)

// NewsSourcesFor returns the feeds an account follows.
func (s *Store) NewsSourcesFor(owner string) ([]NewsSource, error) {
	rows, err := s.db.Query(
		`SELECT name, url, category, tier, kind, enabled FROM news_sources
		 WHERE owner=? ORDER BY name`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NewsSource{}
	for rows.Next() {
		var n NewsSource
		var on int
		if err := rows.Scan(&n.Name, &n.URL, &n.Category, &n.Tier, &n.Kind, &on); err != nil {
			return nil, err
		}
		n.Enabled = on != 0
		out = append(out, n)
	}
	return out, rows.Err()
}

// HasNewsSources reports whether an account has been seeded yet. It is separate
// from NewsSourcesFor because "no rows" and "seeded then emptied" have to mean
// different things: re-seeding somebody who deliberately removed everything
// would put it all back on their next visit.
func (s *Store) HasNewsSources(owner string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM news_seeded WHERE owner=?`, owner).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// SeedNewsSources installs the starting feeds for an account, once. Marking the
// account as seeded is part of the same transaction, so a failure halfway
// cannot leave it half-stocked and considered done.
func (s *Store) SeedNewsSources(owner string, srcs []NewsSource) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM news_seeded WHERE owner=?`, owner).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	stmt, err := tx.Prepare(`INSERT INTO news_sources
		(owner, name, url, category, tier, kind, enabled, added)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT (owner, name) DO NOTHING`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	now := time.Now().UTC().UnixMilli()
	for _, src := range srcs {
		if _, err := stmt.Exec(owner, src.Name, src.URL, src.Category, src.Tier,
			src.Kind, boolInt(src.Enabled), now); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO news_seeded (owner, at) VALUES (?,?)`, owner, now); err != nil {
		return err
	}
	return tx.Commit()
}

// AddNewsSource adds one feed to an account.
func (s *Store) AddNewsSource(owner string, src NewsSource) error {
	src.Name = strings.TrimSpace(src.Name)
	src.URL = strings.TrimSpace(src.URL)
	if src.Name == "" || src.URL == "" {
		return errors.New("kaynağa isim ve adres gerekiyor")
	}
	if !strings.HasPrefix(src.URL, "https://") && !strings.HasPrefix(src.URL, "http://") {
		return errors.New("adres http:// veya https:// ile başlamalı")
	}
	if src.Category == "" {
		src.Category = "makro"
	}
	if src.Tier == "" {
		src.Tier = "ajans"
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM news_sources WHERE owner=?`, owner).Scan(&n); err != nil {
		return err
	}
	if n >= MaxNewsSourcesPerOwner {
		return ErrNewsSourcesFull
	}
	_, err = tx.Exec(`INSERT INTO news_sources
		(owner, name, url, category, tier, kind, enabled, added) VALUES (?,?,?,?,?,?,1,?)`,
		owner, src.Name, src.URL, src.Category, src.Tier, src.Kind,
		time.Now().UTC().UnixMilli())
	if err != nil && strings.Contains(strings.ToUpper(err.Error()), "UNIQUE") {
		return ErrSourceNameTaken
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// RemoveNewsSource drops one feed from an account.
func (s *Store) RemoveNewsSource(owner, name string) error {
	res, err := s.db.Exec(`DELETE FROM news_sources WHERE owner=? AND name=?`, owner, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("kaynak bulunamadı: %q", name)
	}
	return nil
}

// SetNewsSourceEnabled turns one feed on or off for an account, and unlike the
// in-memory switch it replaced, the choice survives a restart.
func (s *Store) SetNewsSourceEnabled(owner, name string, on bool) error {
	res, err := s.db.Exec(`UPDATE news_sources SET enabled=? WHERE owner=? AND name=?`,
		boolInt(on), owner, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("kaynak bulunamadı: %q", name)
	}
	return nil
}

// AllEnabledNewsSources returns every feed anyone has switched on, once per
// distinct address. The collector works from this: a feed two accounts follow
// is downloaded once and its headlines serve both.
func (s *Store) AllEnabledNewsSources() ([]NewsSource, error) {
	// One row per address and format: the name only labels the download in the
	// log, since every account reads the headlines under its own name for it.
	rows, err := s.db.Query(
		`SELECT MIN(name), url, MIN(category), MIN(tier), kind FROM news_sources
		 WHERE enabled=1 GROUP BY url, kind ORDER BY MIN(name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NewsSource{}
	for rows.Next() {
		var n NewsSource
		if err := rows.Scan(&n.Name, &n.URL, &n.Category, &n.Tier, &n.Kind); err != nil {
			return nil, err
		}
		n.Enabled = true
		out = append(out, n)
	}
	return out, rows.Err()
}
