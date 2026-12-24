package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// terminalSchema holds the tables the three terminal pages need: the watchlist,
// the news feed, chart drawings and saved chart snapshots.
const terminalSchema = `
-- Keyed on (owner, symbol): with the symbol alone, one account watching BTCUSDT
-- would stop every other account from watching it.
CREATE TABLE IF NOT EXISTS watchlist (
  owner    TEXT NOT NULL DEFAULT '',
  symbol   TEXT NOT NULL,
  favorite INTEGER NOT NULL DEFAULT 0,
  rank     INTEGER NOT NULL DEFAULT 0,
  added    INTEGER NOT NULL,
  PRIMARY KEY (owner, symbol)
);

-- One row per headline. id is derived from the feed's address and the item's own
-- guid, so refetching the same feed updates rather than duplicates. It is keyed
-- on the address, not the source's name: names are chosen per account, and a
-- feed someone else named "Reuters" must not be able to overwrite Reuters'.
-- Headlines are shared, but who sees one is decided by feed: an account is shown
-- the rows whose feed is among its own sources.
-- favorite is no longer read; stars live per account in news_favorites. The
-- column stays because SQLite cannot drop it from a database already in use.
CREATE TABLE IF NOT EXISTS news (
  id        TEXT PRIMARY KEY,
  source    TEXT NOT NULL,
  feed      TEXT NOT NULL DEFAULT '',
  title     TEXT NOT NULL,
  url       TEXT NOT NULL DEFAULT '',
  summary   TEXT NOT NULL DEFAULT '',
  symbols   TEXT NOT NULL DEFAULT '',
  published INTEGER NOT NULL,
  fetched   INTEGER NOT NULL,
  favorite  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS news_published ON news (published DESC);
CREATE INDEX IF NOT EXISTS news_favorite ON news (favorite, published DESC);

-- A star belongs to the account that set it. One shared flag let anyone's star
-- show for everyone, and keep a headline alive for everyone.
CREATE TABLE IF NOT EXISTS news_favorites (
  owner   TEXT NOT NULL,
  news_id TEXT NOT NULL,
  created INTEGER NOT NULL,
  PRIMARY KEY (owner, news_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS news_favorites_news ON news_favorites (news_id);

-- A drawing belongs to a symbol. interval is empty when the drawing should show
-- on every timeframe, which is what a trader expects from a support level; tools
-- that describe a specific bar range pin themselves to the timeframe they were
-- drawn on.
-- Keyed on (owner, id) because the id comes from the browser: two accounts can
-- pick the same one, and with a global key the second write would be swallowed.
-- space separates the chart a person draws on by hand (empty) from one the
-- detector fills in (a name). Both live here so the two can be compared side by
-- side, but nothing generated ever appears among objects placed deliberately.
CREATE TABLE IF NOT EXISTS drawings (
  id       TEXT NOT NULL,
  owner    TEXT NOT NULL DEFAULT '',
  space    TEXT NOT NULL DEFAULT '',
  symbol   TEXT NOT NULL,
  interval TEXT NOT NULL DEFAULT '',
  tool     TEXT NOT NULL,
  data     TEXT NOT NULL,
  updated  INTEGER NOT NULL,
  PRIMARY KEY (owner, id)
);

-- A snapshot is the saved chart: the picture plus everything needed to reopen
-- the same view live, so a review is never limited to looking at a flat image.
CREATE TABLE IF NOT EXISTS snapshots (
  id       INTEGER PRIMARY KEY AUTOINCREMENT,
  owner    TEXT NOT NULL DEFAULT '',
  name     TEXT NOT NULL,
  symbol   TEXT NOT NULL,
  interval TEXT NOT NULL,
  note     TEXT NOT NULL DEFAULT '',
  tags     TEXT NOT NULL DEFAULT '',
  from_ts  INTEGER NOT NULL DEFAULT 0,
  to_ts    INTEGER NOT NULL DEFAULT 0,
  drawings TEXT NOT NULL DEFAULT '[]',
  image    BLOB,
  created  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS snapshots_created ON snapshots (created DESC);
`

/* ── watchlist ──────────────────────────────────────────────────────────── */

// WatchItem is one row of the watchlist.
type WatchItem struct {
	Symbol   string    `json:"symbol"`
	Favorite bool      `json:"favorite"`
	Rank     int       `json:"rank"`
	Added    time.Time `json:"added"`
}

// Watchlist returns owner's tracked symbols, favourites first, then by rank.
func (s *Store) Watchlist(owner string) ([]WatchItem, error) {
	rows, err := s.db.Query(`SELECT symbol, favorite, rank, added FROM watchlist
		WHERE owner=? ORDER BY favorite DESC, rank, symbol`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WatchItem{}
	for rows.Next() {
		var w WatchItem
		var fav int
		var ms int64
		if err := rows.Scan(&w.Symbol, &fav, &w.Rank, &ms); err != nil {
			return nil, err
		}
		w.Favorite = fav != 0
		w.Added = time.UnixMilli(ms).UTC()
		out = append(out, w)
	}
	return out, rows.Err()
}

// AllWatchedSymbols returns every symbol any account watches, once each. The
// live collectors work from this: quotes land in one shared hub, so a symbol
// has to stream if anybody at all is watching it.
func (s *Store) AllWatchedSymbols() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT symbol FROM watchlist ORDER BY symbol`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var sym string
		if err := rows.Scan(&sym); err != nil {
			return nil, err
		}
		out = append(out, sym)
	}
	return out, rows.Err()
}

// LiveSymbols lists the symbols owner's pages price live, once each: the
// watchlist, the demo orders and positions, and the journal trades still
// open that were entered since since (the prop panel floats them). The live
// stream sends an account no other symbol's quotes. Journal symbols are as
// typed; the caller makes them canonical.
func (s *Store) LiveSymbols(owner string, since time.Time) ([]string, error) {
	rows, err := s.db.Query(`SELECT symbol FROM watchlist WHERE owner=?
		UNION SELECT symbol FROM demo_orders WHERE owner=? AND status=?
		UNION SELECT symbol FROM demo_positions WHERE owner=? AND outcome=?
		UNION SELECT symbol FROM journal_trades WHERE owner=? AND outcome='open' AND lots > 0 AND entry_ts >= ?`,
		owner, owner, DemoPending, owner, DemoOpen, owner, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var sym string
		if err := rows.Scan(&sym); err != nil {
			return nil, err
		}
		out = append(out, sym)
	}
	return out, rows.Err()
}

// MaxWatchPerOwner bounds one account's watchlist. Every watched symbol is
// polled for every account (AllWatchedSymbols), one after another against the
// providers' shared quotas, so a list of hundreds would slow everyone's prices.
const MaxWatchPerOwner = 100

// ErrWatchlistFull is AddWatch's answer to a full list.
var ErrWatchlistFull = fmt.Errorf("izleme listesine en fazla %d sembol eklenebilir; önce birini çıkarın", MaxWatchPerOwner)

// AddWatch inserts a symbol for owner, keeping its favourite flag if it is
// already there. The rank runs per account, so one person's ordering is not
// pushed around by what anyone else adds. A full list takes no new symbol
// (ErrWatchlistFull) but still answers for one it holds.
func (s *Store) AddWatch(owner, symbol string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n, have int
	if err := tx.QueryRow(`SELECT COUNT(*), COALESCE(SUM(symbol=?), 0) FROM watchlist WHERE owner=?`,
		symbol, owner).Scan(&n, &have); err != nil {
		return err
	}
	if have > 0 {
		return nil
	}
	if n >= MaxWatchPerOwner {
		return ErrWatchlistFull
	}
	if _, err := tx.Exec(`INSERT INTO watchlist (owner, symbol, favorite, rank, added)
		VALUES (?, ?, 0, (SELECT COALESCE(MAX(rank), 0) + 1 FROM watchlist WHERE owner=?), ?)`,
		owner, symbol, owner, time.Now().UTC().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoveWatch drops a symbol from owner's watchlist. Its drawings are left
// alone so re-adding the symbol brings the analysis back.
func (s *Store) RemoveWatch(owner, symbol string) error {
	res, err := s.db.Exec(`DELETE FROM watchlist WHERE owner=? AND symbol=?`, owner, symbol)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%q izleme listesinde değil", symbol)
	}
	return nil
}

// SetWatchFavorite pins or unpins a symbol for owner.
func (s *Store) SetWatchFavorite(owner, symbol string, fav bool) error {
	n := 0
	if fav {
		n = 1
	}
	res, err := s.db.Exec(`UPDATE watchlist SET favorite=? WHERE owner=? AND symbol=?`,
		n, owner, symbol)
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return fmt.Errorf("%q izleme listesinde değil", symbol)
	}
	return nil
}

// ReorderWatch writes a new manual order for owner, so a dragged watchlist
// stays put.
func (s *Store) ReorderWatch(owner string, symbols []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`UPDATE watchlist SET rank=? WHERE owner=? AND symbol=?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, sym := range symbols {
		if _, err := stmt.Exec(i, owner, sym); err != nil {
			return err
		}
	}
	return tx.Commit()
}

/* ── news ───────────────────────────────────────────────────────────────── */

// NewsItem is one headline.
type NewsItem struct {
	ID string `json:"id"`
	// Source is the name the reading account gave the feed. It is resolved per
	// account on the way out, since two accounts may name one feed differently.
	Source string `json:"source"`
	// Feed is the address the headline was fetched from: what decides who may
	// see it and what its id is derived from.
	Feed      string    `json:"-"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Summary   string    `json:"summary"`
	Symbols   []string  `json:"symbols"`
	Published time.Time `json:"published"`
	Fetched   time.Time `json:"fetched"`
	Favorite  bool      `json:"favorite"`
}

// PutNews upserts headlines. Stars are kept elsewhere, so a refresh cannot clear
// one.
//
// A headline already stored under another id from the same feed and link is the
// same story: before ids were derived from the feed's address they came from
// its name. That older row is replaced by this one, and any star on it moves
// across, so the change of scheme neither duplicates a story nor loses a star.
func (s *Store) PutNews(items []NewsItem) (added int, err error) {
	if len(items) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO news (id, source, feed, title, url, summary, symbols, published, fetched, favorite)
		VALUES (?,?,?,?,?,?,?,?,?,0)
		ON CONFLICT (id) DO UPDATE SET
		  title=excluded.title, url=excluded.url, summary=excluded.summary,
		  symbols=excluded.symbols, published=excluded.published`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	moveStars, err := tx.Prepare(`UPDATE OR IGNORE news_favorites SET news_id=?
		WHERE news_id IN (SELECT id FROM news WHERE feed=? AND url=? AND id<>?)`)
	if err != nil {
		return 0, err
	}
	defer moveStars.Close()
	dropStars, err := tx.Prepare(`DELETE FROM news_favorites
		WHERE news_id IN (SELECT id FROM news WHERE feed=? AND url=? AND id<>?)`)
	if err != nil {
		return 0, err
	}
	defer dropStars.Close()
	dropOld, err := tx.Prepare(`DELETE FROM news WHERE feed=? AND url=? AND id<>?`)
	if err != nil {
		return 0, err
	}
	defer dropOld.Close()

	now := time.Now().UTC().UnixMilli()
	for _, it := range items {
		res, err := stmt.Exec(it.ID, it.Source, it.Feed, it.Title, it.URL, it.Summary,
			strings.Join(it.Symbols, ","), it.Published.UTC().UnixMilli(), now)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			added++
		}
		if it.Feed == "" || it.URL == "" {
			continue
		}
		if _, err := moveStars.Exec(it.ID, it.Feed, it.URL, it.ID); err != nil {
			return 0, err
		}
		// UPDATE OR IGNORE leaves behind a star the account had on both rows;
		// that one is a duplicate and goes with its row.
		if _, err := dropStars.Exec(it.Feed, it.URL, it.ID); err != nil {
			return 0, err
		}
		if _, err := dropOld.Exec(it.Feed, it.URL, it.ID); err != nil {
			return 0, err
		}
	}
	return added, tx.Commit()
}

// NewsQuery filters the headline list.
type NewsQuery struct {
	// Owner is the account reading. Only headlines from feeds among its own
	// sources are returned, under the names it gave them. Required: a query
	// without one returns nothing rather than everything.
	Owner         string
	Sources       []string
	Symbol        string
	Search        string
	OnlyFavorites bool
	Since, Until  time.Time
	// Before and BeforeID continue a list past its last headline: only older
	// ones, by published and then id, so a page that ends inside a run
	// published in the same millisecond resumes inside it instead of skipping
	// the rest of the run.
	Before   time.Time
	BeforeID string
	Limit    int
}

// News returns headlines newest first.
func (s *Store) News(q NewsQuery) ([]NewsItem, error) {
	if q.Owner == "" {
		return []NewsItem{}, nil
	}
	// The first three placeholders are the owner, for the name, the star and the
	// feed filter, in the order they appear in the statement below.
	args := []any{q.Owner, q.Owner}
	where := []string{"feed IN (SELECT url FROM news_sources WHERE owner=?" + sourceNames(q.Sources) + ")"}
	args = append(args, q.Owner)
	for _, s := range q.Sources {
		args = append(args, s)
	}
	if q.OnlyFavorites {
		where = append(where, "EXISTS (SELECT 1 FROM news_favorites f WHERE f.owner=? AND f.news_id=news.id)")
		args = append(args, q.Owner)
	}
	if q.Symbol != "" {
		where = append(where, "(','||symbols||',') LIKE ?")
		args = append(args, "%,"+q.Symbol+",%")
	}
	if q.Search != "" {
		where = append(where, "(title LIKE ? OR summary LIKE ?)")
		like := "%" + q.Search + "%"
		args = append(args, like, like)
	}
	if !q.Since.IsZero() {
		where = append(where, "published >= ?")
		args = append(args, q.Since.UTC().UnixMilli())
	}
	if !q.Until.IsZero() {
		where = append(where, "published < ?")
		args = append(args, q.Until.UTC().UnixMilli())
	}
	if !q.Before.IsZero() {
		ms := q.Before.UTC().UnixMilli()
		where = append(where, "(published < ? OR (published = ? AND id < ?))")
		args = append(args, ms, ms, q.BeforeID)
	}
	// One account may follow a feed under two names; the name shown is then the
	// first of them, so a headline still appears once.
	query := `SELECT id,
		  (SELECT MIN(name) FROM news_sources ns WHERE ns.owner=? AND ns.url=news.feed),
		  title, url, summary, symbols, published, fetched,
		  EXISTS (SELECT 1 FROM news_favorites f WHERE f.owner=? AND f.news_id=news.id)
		FROM news WHERE ` + strings.Join(where, " AND ")
	limit := q.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	query += " ORDER BY published DESC, id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NewsItem{}
	for rows.Next() {
		var it NewsItem
		var syms string
		var pub, fet int64
		var fav int
		if err := rows.Scan(&it.ID, &it.Source, &it.Title, &it.URL, &it.Summary, &syms, &pub, &fet, &fav); err != nil {
			return nil, err
		}
		it.Published = time.UnixMilli(pub).UTC()
		it.Fetched = time.UnixMilli(fet).UTC()
		it.Favorite = fav != 0
		if syms != "" {
			it.Symbols = strings.Split(syms, ",")
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// sourceNames narrows the feed filter in News to the named sources, when any
// are given. The names are bound as placeholders after the owner.
func sourceNames(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return " AND name IN (" + placeholders(len(names)) + ")"
}

// NewsCounts reports how many headlines each feed address holds. It is keyed by
// address, not name: the caller pairs it with its own sources, so it learns
// nothing about feeds it does not follow.
func (s *Store) NewsCounts() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT feed, COUNT(*) FROM news WHERE feed<>'' GROUP BY feed`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var feed string
		var n int
		if err := rows.Scan(&feed, &n); err != nil {
			return nil, err
		}
		out[feed] = n
	}
	return out, rows.Err()
}

// SetNewsFavorite stars or unstars a headline for one account. Only a headline
// the account can see may be starred; anything else reads as not found, the
// same answer an id that never existed gets.
func (s *Store) SetNewsFavorite(owner, id string, fav bool) error {
	var visible int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM news WHERE id=?
		AND feed IN (SELECT url FROM news_sources WHERE owner=?)`, id, owner).Scan(&visible)
	if err != nil {
		return err
	}
	if visible == 0 {
		return fmt.Errorf("haber bulunamadı")
	}
	if fav {
		_, err = s.db.Exec(`INSERT OR IGNORE INTO news_favorites (owner, news_id, created) VALUES (?,?,?)`,
			owner, id, time.Now().UTC().UnixMilli())
	} else {
		_, err = s.db.Exec(`DELETE FROM news_favorites WHERE owner=? AND news_id=?`, owner, id)
	}
	return err
}

// PruneNews deletes read-through headlines older than keep. A headline anyone
// has starred stays.
func (s *Store) PruneNews(keep time.Duration) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM news WHERE published < ?
		AND NOT EXISTS (SELECT 1 FROM news_favorites f WHERE f.news_id=news.id)`,
		time.Now().UTC().Add(-keep).UnixMilli())
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

/* ── drawings ───────────────────────────────────────────────────────────── */

// Drawing is one chart object: a trend line, a Fibonacci set, an order block.
// Data carries the tool's own shape (points, style, text) as JSON, so adding a
// tool never needs a migration.
type Drawing struct {
	ID       string          `json:"id"`
	Symbol   string          `json:"symbol"`
	Interval string          `json:"interval"`
	Tool     string          `json:"tool"`
	Data     json.RawMessage `json:"data"`
	Updated  time.Time       `json:"updated"`
}

// Drawings returns what is drawn on a symbol. An empty interval returns all of
// it, whatever timeframe each object was drawn on: the panel shows every
// object on every timeframe and decides per object, from its own data, where
// it is hidden — a level marked on the hourly has to still be there when the
// entry is taken on the five-minute. A named interval keeps the older answer
// (that timeframe's objects plus the ones stored for all of them). Spaces never
// see each other, which is what keeps generated levels out of the chart
// somebody draws on by hand.
func (s *Store) Drawings(owner, space, symbol, interval string) ([]Drawing, error) {
	rows, err := s.db.Query(
		`SELECT id, symbol, interval, tool, data, updated FROM drawings
		 WHERE owner=? AND space=? AND symbol=? AND (?='' OR interval='' OR interval=?) ORDER BY updated`,
		owner, space, symbol, interval, interval)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Drawing{}
	for rows.Next() {
		var d Drawing
		var raw string
		var ms int64
		if err := rows.Scan(&d.ID, &d.Symbol, &d.Interval, &d.Tool, &raw, &ms); err != nil {
			return nil, err
		}
		d.Data = json.RawMessage(raw)
		d.Updated = time.UnixMilli(ms).UTC()
		out = append(out, d)
	}
	return out, rows.Err()
}

// PutDrawing inserts or updates one drawing.
func (s *Store) PutDrawing(owner, space string, d Drawing) error {
	if d.ID == "" || d.Symbol == "" || d.Tool == "" {
		return fmt.Errorf("çizim id, symbol ve tool gerektirir")
	}
	if len(d.Data) == 0 {
		d.Data = json.RawMessage("{}")
	}
	if err := s.room("drawings", "LENGTH(data)", owner, d.ID, 1, MaxDrawings, int64(len(d.Data)), MaxDrawingBytes, "çizim"); err != nil {
		return err
	}
	// The owner is pinned on conflict too: without it a guessed id would let
	// one account overwrite another's drawing. The space is pinned for the same
	// reason in the other direction — an id colliding across spaces must not let
	// the detector reach into a hand-drawn chart and rewrite an object there.
	res, err := s.db.Exec(`INSERT INTO drawings (id, owner, space, symbol, interval, tool, data, updated)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT (owner, id) DO UPDATE SET
		  symbol=excluded.symbol, interval=excluded.interval,
		  tool=excluded.tool, data=excluded.data, updated=excluded.updated
		WHERE drawings.space=excluded.space`,
		d.ID, owner, space, d.Symbol, d.Interval, d.Tool, string(d.Data), time.Now().UTC().UnixMilli())
	if err != nil {
		return err
	}
	// A refused conflict writes nothing and would otherwise report success —
	// the same silent loss the owner key had before it was part of the key.
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("çizim id'si başka bir alanda kullanılıyor: %s", d.ID)
	}
	return nil
}

// DeleteDrawing removes one object.
func (s *Store) DeleteDrawing(owner, space, id string) error {
	res, err := s.db.Exec(`DELETE FROM drawings WHERE owner=? AND space=? AND id=?`, owner, space, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("çizim bulunamadı")
	}
	return nil
}

// ClearSpace removes everything a space holds for a symbol, on every timeframe.
//
// The detector rewrites its whole reading each time rather than patching it, so
// it needs to clear without knowing which timeframe an earlier build happened
// to pin its objects to.
func (s *Store) ClearSpace(owner, space, symbol string) (int64, error) {
	if space == "" {
		return 0, fmt.Errorf("alan adı gerekli")
	}
	res, err := s.db.Exec(`DELETE FROM drawings WHERE owner=? AND space=? AND symbol=?`,
		owner, space, symbol)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// ClearDrawings removes the objects Drawings would return for the same
// arguments: with an empty interval, everything on the symbol.
func (s *Store) ClearDrawings(owner, space, symbol, interval string) (int64, error) {
	res, err := s.db.Exec(
		`DELETE FROM drawings WHERE owner=? AND space=? AND symbol=? AND (?='' OR interval='' OR interval=?)`,
		owner, space, symbol, interval, interval)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

/* ── snapshots ──────────────────────────────────────────────────────────── */

// Snapshot is a saved chart. Image holds the PNG; List omits it so the gallery
// can be fetched without pulling every picture over the wire.
type Snapshot struct {
	ID       int64           `json:"id"`
	Name     string          `json:"name"`
	Symbol   string          `json:"symbol"`
	Interval string          `json:"interval"`
	Note     string          `json:"note"`
	Tags     []string        `json:"tags"`
	From     time.Time       `json:"from"`
	To       time.Time       `json:"to"`
	Drawings json.RawMessage `json:"drawings,omitempty"`
	Created  time.Time       `json:"created"`
	HasImage bool            `json:"hasImage"`
}

// AddSnapshot stores a saved chart and returns its id.
func (s *Store) AddSnapshot(owner string, snap Snapshot, png []byte) (int64, error) {
	if snap.Name == "" {
		return 0, fmt.Errorf("kayda bir isim gerekiyor")
	}
	bytes := int64(len(png) + len(snap.Drawings) + len(snap.Note))
	if err := s.room("snapshots", "COALESCE(LENGTH(image),0)+LENGTH(drawings)+LENGTH(note)", owner, "", 1, MaxSnapshots, bytes, MaxSnapshotBytes, "kayıtlı grafik"); err != nil {
		return 0, err
	}
	if len(snap.Drawings) == 0 {
		snap.Drawings = json.RawMessage("[]")
	}
	res, err := s.db.Exec(
		`INSERT INTO snapshots (owner, name, symbol, interval, note, tags, from_ts, to_ts, drawings, image, created)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		owner, snap.Name, snap.Symbol, snap.Interval, snap.Note, strings.Join(snap.Tags, ","),
		snap.From.UTC().UnixMilli(), snap.To.UTC().UnixMilli(), string(snap.Drawings),
		png, time.Now().UTC().UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Snapshots lists saved charts newest first, without their images.
func (s *Store) Snapshots(owner, search string) ([]Snapshot, error) {
	sql := `SELECT id, name, symbol, interval, note, tags, from_ts, to_ts, created,
	          CASE WHEN image IS NULL THEN 0 ELSE 1 END
	        FROM snapshots WHERE owner=?`
	args := []any{owner}
	if search != "" {
		// Parenthesised: without it the OR chain would reach past the owner
		// test and list everyone's charts.
		sql += ` AND (name LIKE ? OR note LIKE ? OR tags LIKE ? OR symbol LIKE ?)`
		like := "%" + search + "%"
		args = append(args, like, like, like, like)
	}
	sql += ` ORDER BY created DESC`
	rows, err := s.db.Query(sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Snapshot{}
	for rows.Next() {
		s, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Snapshot returns one saved chart including the drawings needed to reopen it.
func (s *Store) Snapshot(owner string, id int64) (Snapshot, error) {
	row := s.db.QueryRow(
		`SELECT id, name, symbol, interval, note, tags, from_ts, to_ts, created,
		   CASE WHEN image IS NULL THEN 0 ELSE 1 END, drawings
		 FROM snapshots WHERE owner=? AND id=?`, owner, id)
	var snap Snapshot
	var tags string
	var from, to, created int64
	var hasImg int
	var draw string
	if err := row.Scan(&snap.ID, &snap.Name, &snap.Symbol, &snap.Interval, &snap.Note,
		&tags, &from, &to, &created, &hasImg, &draw); err != nil {
		if err == sql.ErrNoRows {
			return snap, fmt.Errorf("kayıt bulunamadı")
		}
		return snap, err
	}
	fillSnapshot(&snap, tags, from, to, created, hasImg)
	snap.Drawings = json.RawMessage(draw)
	return snap, nil
}

// SnapshotImage returns the stored PNG.
func (s *Store) SnapshotImage(owner string, id int64) ([]byte, error) {
	var img []byte
	err := s.db.QueryRow(`SELECT image FROM snapshots WHERE owner=? AND id=?`, owner, id).Scan(&img)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("kayıt bulunamadı")
	}
	if err != nil {
		return nil, err
	}
	if len(img) == 0 {
		return nil, fmt.Errorf("bu kaydın görüntüsü yok")
	}
	return img, nil
}

// UpdateSnapshot renames a saved chart and edits its note and tags.
func (s *Store) UpdateSnapshot(owner string, id int64, name, note string, tags []string) error {
	if name == "" {
		return fmt.Errorf("kayda bir isim gerekiyor")
	}
	res, err := s.db.Exec(`UPDATE snapshots SET name=?, note=?, tags=? WHERE owner=? AND id=?`,
		name, note, strings.Join(tags, ","), owner, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("kayıt bulunamadı")
	}
	return nil
}

// DeleteSnapshot removes a saved chart.
func (s *Store) DeleteSnapshot(owner string, id int64) error {
	res, err := s.db.Exec(`DELETE FROM snapshots WHERE owner=? AND id=?`, owner, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("kayıt bulunamadı")
	}
	return nil
}

type scanner interface{ Scan(...any) error }

func scanSnapshot(rows scanner) (Snapshot, error) {
	var snap Snapshot
	var tags string
	var from, to, created int64
	var hasImg int
	if err := rows.Scan(&snap.ID, &snap.Name, &snap.Symbol, &snap.Interval, &snap.Note,
		&tags, &from, &to, &created, &hasImg); err != nil {
		return snap, err
	}
	fillSnapshot(&snap, tags, from, to, created, hasImg)
	return snap, nil
}

func fillSnapshot(snap *Snapshot, tags string, from, to, created int64, hasImg int) {
	if tags != "" {
		snap.Tags = strings.Split(tags, ",")
	} else {
		snap.Tags = []string{}
	}
	snap.From = time.UnixMilli(from).UTC()
	snap.To = time.UnixMilli(to).UTC()
	snap.Created = time.UnixMilli(created).UTC()
	snap.HasImage = hasImg != 0
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
