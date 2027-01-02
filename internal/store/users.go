package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// usersSchema holds accounts, their sessions and the sign-in log.
//
// A session row stores the SHA-256 of the token, never the token: the cookie
// is the only copy of the secret, so a backup of this file cannot be replayed
// as somebody's login. Sessions are rows rather than signed tokens precisely so
// that signing out, "sign out everywhere" and a password change actually end
// them on the server.
const usersSchema = `
CREATE TABLE IF NOT EXISTS users (
  id          INTEGER PRIMARY KEY,
  email       TEXT NOT NULL UNIQUE COLLATE NOCASE,
  password    TEXT NOT NULL,
  created     INTEGER NOT NULL,
  pw_changed  INTEGER NOT NULL,
  username    TEXT COLLATE NOCASE,
  first_name  TEXT NOT NULL DEFAULT '',
  last_name   TEXT NOT NULL DEFAULT '',
  role        TEXT NOT NULL DEFAULT 'user'
);
CREATE TABLE IF NOT EXISTS sessions (
  hash       TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created    INTEGER NOT NULL,
  last_seen  INTEGER NOT NULL,
  expires    INTEGER NOT NULL,
  ip         TEXT NOT NULL DEFAULT '',
  agent      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions (user_id);
CREATE TABLE IF NOT EXISTS auth_events (
  id       INTEGER PRIMARY KEY,
  ts       INTEGER NOT NULL,
  user_id  INTEGER,
  email    TEXT NOT NULL DEFAULT '',
  kind     TEXT NOT NULL,
  ip       TEXT NOT NULL DEFAULT '',
  agent    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS auth_events_ts ON auth_events (ts DESC);
-- Numbers of accounts that are gone (DeleteUser), so none is given out again.
CREATE TABLE IF NOT EXISTS deleted_accounts (
  id  INTEGER PRIMARY KEY,
  at  INTEGER NOT NULL
);
`

var (
	ErrUserNotFound  = errors.New("kullanıcı bulunamadı")
	ErrEmailTaken    = errors.New("bu e-posta ile bir hesap zaten var")
	ErrUsernameTaken = errors.New("bu kullanıcı adı alınmış")
	ErrNoSession     = errors.New("oturum yok ya da süresi dolmuş")
)

// Roles. An admin reviews sign-up requests; everyone else is a user.
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// migrateUsers adds the profile columns to a users table created before
// sign-up existed, and the username index, which cannot go in the schema for
// the same reason as the owner indexes: on an old table the column is not
// there yet when the schema runs.
//
// Every account that exists at the moment the role column is first added was
// made by the operator on the host with `trader user add`, so each is marked
// admin. Accounts created afterwards default to user.
func migrateUsers(db *sql.DB) error {
	hadRole, err := hasColumn(db, "users", "role")
	if err != nil {
		return err
	}
	for _, c := range []struct{ column, def string }{
		{"username", "TEXT COLLATE NOCASE"},
		{"first_name", "TEXT NOT NULL DEFAULT ''"},
		{"last_name", "TEXT NOT NULL DEFAULT ''"},
		{"role", "TEXT NOT NULL DEFAULT 'user'"},
	} {
		has, err := hasColumn(db, "users", c.column)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := db.Exec("ALTER TABLE users ADD COLUMN " + c.column + " " + c.def); err != nil {
			return fmt.Errorf("users.%s: %w", c.column, err)
		}
	}
	if !hadRole {
		if _, err := db.Exec(`UPDATE users SET role = 'admin'`); err != nil {
			return err
		}
	}
	_, err = db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS users_username ON users (username COLLATE NOCASE) WHERE username IS NOT NULL`)
	return err
}

// User is an account.
type User struct {
	ID              int64     `json:"id"`
	Email           string    `json:"email"`
	Username        string    `json:"username"`
	FirstName       string    `json:"firstName"`
	LastName        string    `json:"lastName"`
	Role            string    `json:"role"`
	PasswordHash    string    `json:"-"`
	Created         time.Time `json:"created"`
	PasswordChanged time.Time `json:"passwordChanged"`
}

// IsAdmin reports whether the account reviews sign-up requests.
func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

// Owner is the key every personal row is filed under. It is derived from the
// numeric id, not the address, so changing an email moves nothing.
func (u User) Owner() string { return OwnerKey(u.ID) }

// OwnerKey formats a user id as an owner key.
func OwnerKey(id int64) string { return "user:" + strconv.FormatInt(id, 10) }

// NormalizeEmail is the one place an address is canonicalised, so lookups,
// uniqueness and throttling all agree on what "the same address" means.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// CountUsers reports how many accounts exist.
func (s *Store) CountUsers() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// NewUser is what CreateUser needs.
type NewUser struct {
	Email, PasswordHash           string
	Username, FirstName, LastName string
	Role                          string
}

// CreateUser adds an account with an already-hashed password.
func (s *Store) CreateUser(email, passwordHash string, now time.Time) (User, error) {
	return s.CreateUserWith(NewUser{Email: email, PasswordHash: passwordHash}, now)
}

// CreateUserWith adds an account with its profile.
func (s *Store) CreateUserWith(n NewUser, now time.Time) (User, error) {
	return createUser(s.db, n, now)
}

type execer interface {
	Exec(string, ...any) (sql.Result, error)
}

func createUser(db execer, n NewUser, now time.Time) (User, error) {
	email := NormalizeEmail(n.Email)
	if email == "" || !strings.Contains(email, "@") {
		return User{}, errors.New("geçerli bir e-posta gerekiyor")
	}
	role := n.Role
	if role == "" {
		role = RoleUser
	}
	var username any
	if n.Username != "" {
		username = NormalizeUsername(n.Username)
	}
	ms := now.UTC().UnixMilli()
	// The number is one past every account there is or was. Left to SQLite it
	// would be one past those there are, and the newest account deleted would
	// hand its number — the key of its rows in older backups, and of whatever
	// the running service still remembers under it — to the next person.
	res, err := db.Exec(`INSERT INTO users (id, email, password, created, pw_changed, username, first_name, last_name, role)
		VALUES (1 + MAX((SELECT COALESCE(MAX(id), 0) FROM users), (SELECT COALESCE(MAX(id), 0) FROM deleted_accounts)),?,?,?,?,?,?,?,?)`, email, n.PasswordHash, ms, ms, username, n.FirstName, n.LastName, role)
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "users.email"):
			return User{}, ErrEmailTaken
		case strings.Contains(err.Error(), "users_username"), strings.Contains(err.Error(), "users.username"):
			return User{}, ErrUsernameTaken
		case strings.Contains(err.Error(), "UNIQUE"):
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	id, _ := res.LastInsertId()
	u := User{ID: id, Email: email, FirstName: n.FirstName, LastName: n.LastName, Role: role,
		PasswordHash: n.PasswordHash, Created: time.UnixMilli(ms).UTC(), PasswordChanged: time.UnixMilli(ms).UTC()}
	if s, ok := username.(string); ok {
		u.Username = s
	}
	return u, nil
}

// NormalizeUsername is the stored form of a username.
func NormalizeUsername(u string) string {
	return strings.ToLower(strings.TrimSpace(u))
}

const userColumns = `id, email, password, created, pw_changed, COALESCE(username, ''), first_name, last_name, role`

// UserByEmail looks an account up by address, case-insensitively.
func (s *Store) UserByEmail(email string) (User, error) {
	return s.scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE email = ?`, NormalizeEmail(email)))
}

// UserByUsername looks an account up by username, case-insensitively.
func (s *Store) UserByUsername(username string) (User, error) {
	return s.scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE username = ?`, NormalizeUsername(username)))
}

// UserByLogin resolves what someone typed into the sign-in form: an address
// if it has an @, a username otherwise.
func (s *Store) UserByLogin(login string) (User, error) {
	if strings.Contains(login, "@") {
		return s.UserByEmail(login)
	}
	return s.UserByUsername(login)
}

// UserByID looks an account up by id.
func (s *Store) UserByID(id int64) (User, error) {
	return s.scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

// SetRole makes an account an admin or a user.
func (s *Store) SetRole(userID int64, role string) error {
	if role != RoleAdmin && role != RoleUser {
		return errors.New("bilinmeyen rol")
	}
	res, err := s.db.Exec(`UPDATE users SET role=? WHERE id=?`, role, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrUserNotFound
	}
	return nil
}

// SetProfile sets an account's username and name. Empty fields are left as
// they are.
func (s *Store) SetProfile(userID int64, username, first, last string) error {
	var err error
	if username != "" {
		_, err = s.db.Exec(`UPDATE users SET username=? WHERE id=?`, NormalizeUsername(username), userID)
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return ErrUsernameTaken
		}
		if err != nil {
			return err
		}
	}
	if first != "" {
		if _, err = s.db.Exec(`UPDATE users SET first_name=? WHERE id=?`, first, userID); err != nil {
			return err
		}
	}
	if last != "" {
		_, err = s.db.Exec(`UPDATE users SET last_name=? WHERE id=?`, last, userID)
	}
	return err
}

// Users lists every account.
func (s *Store) Users() ([]User, error) {
	rows, err := s.db.Query(`SELECT ` + userColumns + ` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := s.scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

type rowScanner interface{ Scan(...any) error }

func (s *Store) scanUser(r rowScanner) (User, error) {
	var u User
	var created, changed int64
	if err := r.Scan(&u.ID, &u.Email, &u.PasswordHash, &created, &changed, &u.Username, &u.FirstName, &u.LastName, &u.Role); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		return User{}, err
	}
	u.Created = time.UnixMilli(created).UTC()
	u.PasswordChanged = time.UnixMilli(changed).UTC()
	return u, nil
}

// SetPassword replaces an account's password and ends every one of its
// sessions in the same transaction: a password change is how someone who
// suspects a leak throws the intruder out, so it must not leave their
// session standing.
func (s *Store) SetPassword(userID int64, passwordHash string, now time.Time) (ended int64, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE users SET password=?, pw_changed=? WHERE id=?`, passwordHash, now.UTC().UnixMilli(), userID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrUserNotFound
	}
	res, err = tx.Exec(`DELETE FROM sessions WHERE user_id=?`, userID)
	if err != nil {
		return 0, err
	}
	ended, _ = res.RowsAffected()
	if _, err := tx.Exec(`DELETE FROM push_subs WHERE owner=?`, OwnerKey(userID)); err != nil {
		return 0, err
	}
	return ended, tx.Commit()
}

/* ── sessions ───────────────────────────────────────────────────────────── */

// Session is one signed-in browser.
type Session struct {
	Hash     string    `json:"-"`
	UserID   int64     `json:"userId"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"lastSeen"`
	Expires  time.Time `json:"expires"`
	IP       string    `json:"ip"`
	Agent    string    `json:"agent"`
}

// CreateSession stores a new session.
func (s *Store) CreateSession(ss Session) error {
	_, err := s.db.Exec(`INSERT INTO sessions (hash, user_id, created, last_seen, expires, ip, agent) VALUES (?,?,?,?,?,?,?)`,
		ss.Hash, ss.UserID, ss.Created.UTC().UnixMilli(), ss.LastSeen.UTC().UnixMilli(), ss.Expires.UTC().UnixMilli(),
		truncate(ss.IP, 64), truncate(ss.Agent, 256))
	return err
}

// SessionUser resolves a token hash to its account. A session past its
// absolute expiry, or idle for longer than idle, is deleted and reported as
// missing — the same answer as a token that never existed.
func (s *Store) SessionUser(hash string, now time.Time, idle time.Duration) (User, Session, error) {
	var ss Session
	var u User
	var created, seen, expires, uCreated, uChanged int64
	err := s.db.QueryRow(`
		SELECT s.hash, s.user_id, s.created, s.last_seen, s.expires, s.ip, s.agent,
		       u.id, u.email, u.password, u.created, u.pw_changed,
		       COALESCE(u.username, ''), u.first_name, u.last_name, u.role
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.hash = ?`, hash).Scan(
		&ss.Hash, &ss.UserID, &created, &seen, &expires, &ss.IP, &ss.Agent,
		&u.ID, &u.Email, &u.PasswordHash, &uCreated, &uChanged,
		&u.Username, &u.FirstName, &u.LastName, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, Session{}, ErrNoSession
	}
	if err != nil {
		return User{}, Session{}, err
	}
	ss.Created, ss.LastSeen, ss.Expires = time.UnixMilli(created).UTC(), time.UnixMilli(seen).UTC(), time.UnixMilli(expires).UTC()
	u.Created, u.PasswordChanged = time.UnixMilli(uCreated).UTC(), time.UnixMilli(uChanged).UTC()
	if !now.Before(ss.Expires) || now.Sub(ss.LastSeen) >= idle {
		s.db.Exec(`DELETE FROM sessions WHERE hash=?`, hash)
		return User{}, Session{}, ErrNoSession
	}
	return u, ss, nil
}

// TouchSession records activity on a session.
func (s *Store) TouchSession(hash string, now time.Time) error {
	_, err := s.db.Exec(`UPDATE sessions SET last_seen=? WHERE hash=?`, now.UTC().UnixMilli(), hash)
	return err
}

// Ending a session on purpose — signing out, signing out elsewhere, a new
// password — also stops the notifications of the browsers it covered
// (push.go). A session that only ran out does not: notifications are for a
// phone whose app stays closed.

// DeleteSession ends one session.
func (s *Store) DeleteSession(hash string) error {
	_, err := s.endSessions(`DELETE FROM sessions WHERE hash=?`, []any{hash},
		`DELETE FROM push_subs WHERE session=?`, []any{hash})
	return err
}

// DeleteUserSessions ends every session of an account.
func (s *Store) DeleteUserSessions(userID int64) (int64, error) {
	return s.endSessions(`DELETE FROM sessions WHERE user_id=?`, []any{userID},
		`DELETE FROM push_subs WHERE owner=?`, []any{OwnerKey(userID)})
}

// DeleteOtherSessions ends every session of an account except keep.
func (s *Store) DeleteOtherSessions(userID int64, keep string) (int64, error) {
	return s.endSessions(`DELETE FROM sessions WHERE user_id=? AND hash<>?`, []any{userID, keep},
		`DELETE FROM push_subs WHERE owner=? AND session<>?`, []any{OwnerKey(userID), keep})
}

// endSessions deletes sessions and their subscriptions together, and says
// how many sessions ended.
func (s *Store) endSessions(sessions string, sargs []any, subs string, pargs []any) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(sessions, sargs...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if _, err := tx.Exec(subs, pargs...); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// SessionsFor lists an account's sessions, most recently used first.
func (s *Store) SessionsFor(userID int64) ([]Session, error) {
	rows, err := s.db.Query(`SELECT hash, user_id, created, last_seen, expires, ip, agent
		FROM sessions WHERE user_id=? ORDER BY last_seen DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var ss Session
		var c, l, e int64
		if err := rows.Scan(&ss.Hash, &ss.UserID, &c, &l, &e, &ss.IP, &ss.Agent); err != nil {
			return nil, err
		}
		ss.Created, ss.LastSeen, ss.Expires = time.UnixMilli(c).UTC(), time.UnixMilli(l).UTC(), time.UnixMilli(e).UTC()
		out = append(out, ss)
	}
	return out, rows.Err()
}

// PruneSessions deletes expired and idle sessions.
func (s *Store) PruneSessions(now time.Time, idle time.Duration) (int64, error) {
	ms := now.UTC().UnixMilli()
	res, err := s.db.Exec(`DELETE FROM sessions WHERE expires <= ? OR last_seen <= ?`, ms, ms-idle.Milliseconds())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

/* ── sign-in log ────────────────────────────────────────────────────────── */

// AuthEvent is one line of the sign-in log.
type AuthEvent struct {
	Time   time.Time `json:"time"`
	UserID int64     `json:"userId,omitempty"`
	Email  string    `json:"email"`
	Kind   string    `json:"kind"`
	IP     string    `json:"ip"`
	Agent  string    `json:"agent"`
}

// LogAuthEvent appends to the sign-in log. The log is kept for 180 days;
// PruneAuthEvents does that.
func (s *Store) LogAuthEvent(e AuthEvent) error {
	var uid any
	if e.UserID != 0 {
		uid = e.UserID
	}
	_, err := s.db.Exec(`INSERT INTO auth_events (ts, user_id, email, kind, ip, agent) VALUES (?,?,?,?,?,?)`,
		e.Time.UTC().UnixMilli(), uid, truncate(NormalizeEmail(e.Email), 254), e.Kind, truncate(e.IP, 64), truncate(e.Agent, 256))
	return err
}

// AuthEvents returns the most recent log entries.
func (s *Store) AuthEvents(limit int) ([]AuthEvent, error) {
	rows, err := s.db.Query(`SELECT ts, COALESCE(user_id, 0), email, kind, ip, agent FROM auth_events ORDER BY ts DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuthEvent
	for rows.Next() {
		var e AuthEvent
		var ts int64
		if err := rows.Scan(&ts, &e.UserID, &e.Email, &e.Kind, &e.IP, &e.Agent); err != nil {
			return nil, err
		}
		e.Time = time.UnixMilli(ts).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// PruneAuthEvents drops log entries older than keep.
func (s *Store) PruneAuthEvents(now time.Time, keep time.Duration) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM auth_events WHERE ts < ?`, now.Add(-keep).UTC().UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

/* ── ownership transfer ─────────────────────────────────────────────────── */

// personalTables are every table filed by owner: the ones ClaimUnowned covers
// plus the news-source tables, which are keyed on owner rather than merely
// carrying it.
var personalTables = append(append([]string{}, ownedTables...), "news_sources", "news_seeded", "news_favorites",
	"demo_accounts", "demos", "demo_orders", "demo_positions", "demo_payouts")

// ReassignOwner moves every personal row from one owner key to another, all or
// nothing. It is how the data kept under "local" before accounts existed
// becomes the first account's. A clash — the target already holding a row
// with the same key — aborts the whole move rather than silently keeping one
// side, so nothing is lost either way.
func (s *Store) ReassignOwner(from, to string) (map[string]int64, error) {
	if from == "" || to == "" || from == to {
		return nil, errors.New("geçersiz sahip devri")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	moved := map[string]int64{}
	for _, t := range personalTables {
		res, err := tx.Exec(fmt.Sprintf("UPDATE %s SET owner=? WHERE owner=?", t), to, from)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			moved[t] = n
		}
	}
	return moved, tx.Commit()
}

// SchemaCheck runs one cheap query over each table a migration has touched,
// naming the columns added later. A migration that logged cleanly but left a
// column out fails here instead of on some user's first request.
func (s *Store) SchemaCheck() error {
	for _, q := range []string{
		`SELECT COUNT(*) FROM drawings WHERE space = '' AND owner = ''`,
		`SELECT COUNT(*) FROM journal_trades WHERE owner = ''`,
		`SELECT COUNT(*) FROM news_sources WHERE kind = ''`,
		`SELECT COUNT(*) FROM users WHERE pw_changed = 0 AND role = '' AND username IS NULL AND first_name = ''`,
		`SELECT COUNT(*) FROM registrations WHERE status = '' AND activation_hash IS NULL`,
		`SELECT COUNT(*) FROM password_resets WHERE used IS NULL`,
		`SELECT COUNT(*) FROM sessions WHERE expires = 0`,
		`SELECT COUNT(*) FROM auth_events WHERE kind = ''`,
		`SELECT COUNT(*) FROM calendar_events WHERE tentative = 0 AND all_day = 0 AND url = ''`,
		`SELECT COUNT(*) FROM user_prefs WHERE key = ''`,
		`SELECT COUNT(*) FROM prop_profiles WHERE reset_minute = 0 AND daily_of_day = 0 AND daily_pauses = 0 AND program = '' AND phase = ''`,
		`SELECT COUNT(*) FROM demos WHERE state = '' AND rules = '' AND picked = 0 AND after = 0 AND payout = '' AND taken = 0 AND day_taken = 0 AND floor_at = 0`,
		`SELECT COUNT(*) FROM demo_positions WHERE fee = 0 AND changed = 0 AND demo_id = 0 AND first_stop = 0`,
		`SELECT COUNT(*) FROM demo_orders WHERE changed = 0 AND demo_id = 0`,
		`SELECT COUNT(*) FROM prop_firms WHERE told = 0`,
		`SELECT COUNT(*) FROM prop_programs WHERE updated = 0`,
		`SELECT COUNT(*) FROM prop_marks WHERE marked = 0`,
	} {
		var n int
		if err := s.db.QueryRow(q).Scan(&n); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
