package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// registrationsSchema holds sign-up requests and password resets.
//
// A request is not an account. It becomes one only after an admin approves it
// and the applicant opens the activation link mailed to them — so an address
// nobody controls can never end up holding an account, and a request made with
// someone else's address simply expires.
//
// Usernames are reserved from the moment a request is made: the unique index
// here and the one on users together mean two people cannot both be waiting
// for "ali".
//
// Links are stored as the SHA-256 of their token, like sessions: the database
// never holds anything that could be replayed.
const registrationsSchema = `
CREATE TABLE IF NOT EXISTS registrations (
  id                  INTEGER PRIMARY KEY,
  username            TEXT NOT NULL COLLATE NOCASE,
  first_name          TEXT NOT NULL,
  last_name           TEXT NOT NULL,
  email               TEXT NOT NULL COLLATE NOCASE,
  password            TEXT NOT NULL,
  created             INTEGER NOT NULL,
  ip                  TEXT NOT NULL DEFAULT '',
  agent               TEXT NOT NULL DEFAULT '',
  status              TEXT NOT NULL DEFAULT 'pending',
  decided             INTEGER,
  activation_hash     TEXT,
  activation_expires  INTEGER
);
CREATE UNIQUE INDEX IF NOT EXISTS registrations_username ON registrations (username COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS registrations_email ON registrations (email COLLATE NOCASE);
CREATE UNIQUE INDEX IF NOT EXISTS registrations_activation ON registrations (activation_hash) WHERE activation_hash IS NOT NULL;
CREATE TABLE IF NOT EXISTS password_resets (
  hash     TEXT PRIMARY KEY,
  user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created  INTEGER NOT NULL,
  expires  INTEGER NOT NULL,
  used     INTEGER
);
CREATE INDEX IF NOT EXISTS password_resets_user ON password_resets (user_id);
`

// Registration statuses.
const (
	RegPending  = "pending"
	RegApproved = "approved"
)

var (
	ErrNoRegistration = errors.New("başvuru bulunamadı ya da süresi dolmuş")
	ErrNoReset        = errors.New("bağlantı geçersiz ya da süresi dolmuş")
)

// Registration is a sign-up request.
type Registration struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	FirstName    string    `json:"firstName"`
	LastName     string    `json:"lastName"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Created      time.Time `json:"created"`
	IP           string    `json:"ip"`
	Agent        string    `json:"-"`
	Lang         string    `json:"lang,omitempty"`
	Status       string    `json:"status"`
	// SameEmail counts other requests with the same address — a hint for the
	// reviewer that one of them may not be from the address's owner.
	SameEmail int `json:"sameEmail"`
}

// UsernameTaken reports whether a username belongs to an account or is
// reserved by a request.
func (s *Store) UsernameTaken(username string) (bool, error) {
	u := NormalizeUsername(username)
	var n int
	err := s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM users WHERE username = ?) + (SELECT COUNT(*) FROM registrations WHERE username = ?)`, u, u).Scan(&n)
	return n > 0, err
}

// EmailRegistered reports whether an account already uses the address.
func (s *Store) EmailRegistered(email string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE email = ?`, NormalizeEmail(email)).Scan(&n)
	return n > 0, err
}

// PendingForEmail counts open requests for an address.
func (s *Store) PendingForEmail(email string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM registrations WHERE email = ?`, NormalizeEmail(email)).Scan(&n)
	return n, err
}

// CountPending counts requests waiting for a decision.
func (s *Store) CountPending() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM registrations WHERE status = ?`, RegPending).Scan(&n)
	return n, err
}

// CreateRegistration stores a request. The username check against accounts
// is part of the insert itself, so a name cannot be taken by an activation
// between the check and the write.
func (s *Store) CreateRegistration(r Registration, now time.Time) (int64, error) {
	u := NormalizeUsername(r.Username)
	res, err := s.db.Exec(`
		INSERT INTO registrations (username, first_name, last_name, email, password, created, ip, agent, status, lang)
		SELECT ?,?,?,?,?,?,?,?,?,?
		WHERE NOT EXISTS (SELECT 1 FROM users WHERE username = ?)`,
		u, r.FirstName, r.LastName, NormalizeEmail(r.Email), r.PasswordHash, now.UTC().UnixMilli(),
		truncate(r.IP, 64), truncate(r.Agent, 256), RegPending, r.Lang, u)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return 0, ErrUsernameTaken
		}
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrUsernameTaken
	}
	return res.LastInsertId()
}

// PendingRegistrations lists requests waiting for a decision, oldest first.
func (s *Store) PendingRegistrations() ([]Registration, error) {
	rows, err := s.db.Query(`
		SELECT r.id, r.username, r.first_name, r.last_name, r.email, r.created, r.ip, r.status,
		       (SELECT COUNT(*) FROM registrations o WHERE o.email = r.email AND o.id <> r.id)
		FROM registrations r WHERE r.status = ? ORDER BY r.created`, RegPending)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Registration
	for rows.Next() {
		var r Registration
		var created int64
		if err := rows.Scan(&r.ID, &r.Username, &r.FirstName, &r.LastName, &r.Email, &created, &r.IP, &r.Status, &r.SameEmail); err != nil {
			return nil, err
		}
		r.Created = time.UnixMilli(created).UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}

// RegistrationByID returns one request.
func (s *Store) RegistrationByID(id int64) (Registration, error) {
	var r Registration
	var created int64
	err := s.db.QueryRow(`SELECT id, username, first_name, last_name, email, created, ip, status, lang FROM registrations WHERE id = ?`, id).
		Scan(&r.ID, &r.Username, &r.FirstName, &r.LastName, &r.Email, &created, &r.IP, &r.Status, &r.Lang)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNoRegistration
	}
	r.Created = time.UnixMilli(created).UTC()
	return r, err
}

// ApproveRegistration moves a pending request to approved and stores the
// activation link's hash. Only a pending request can be approved.
func (s *Store) ApproveRegistration(id int64, activationHash string, now, expires time.Time) error {
	res, err := s.db.Exec(`UPDATE registrations SET status=?, decided=?, activation_hash=?, activation_expires=?
		WHERE id=? AND status=?`, RegApproved, now.UTC().UnixMilli(), activationHash, expires.UTC().UnixMilli(), id, RegPending)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoRegistration
	}
	return nil
}

// RejectRegistration deletes a pending request, freeing its username.
func (s *Store) RejectRegistration(id int64) error {
	res, err := s.db.Exec(`DELETE FROM registrations WHERE id=? AND status=?`, id, RegPending)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoRegistration
	}
	return nil
}

// ActivateRegistration turns an approved request into an account, in one
// transaction: the account is created, and this request and every other one
// for the same address are removed. An expired or unknown link, or an address
// that meanwhile got an account, changes nothing.
func (s *Store) ActivateRegistration(activationHash string, now time.Time) (User, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	var r Registration
	var expires int64
	err = tx.QueryRow(`SELECT id, username, first_name, last_name, email, password, activation_expires
		FROM registrations WHERE activation_hash = ? AND status = ?`, activationHash, RegApproved).
		Scan(&r.ID, &r.Username, &r.FirstName, &r.LastName, &r.Email, &r.PasswordHash, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNoRegistration
	}
	if err != nil {
		return User{}, err
	}
	if !now.Before(time.UnixMilli(expires)) {
		return User{}, ErrNoRegistration
	}
	// The username stays reserved by this very row until it is deleted, so
	// the row goes first; the user insert below would otherwise see it taken.
	if _, err := tx.Exec(`DELETE FROM registrations WHERE id = ? OR email = ?`, r.ID, r.Email); err != nil {
		return User{}, err
	}
	u, err := createUser(tx, NewUser{Email: r.Email, PasswordHash: r.PasswordHash, Username: r.Username,
		FirstName: r.FirstName, LastName: r.LastName, Role: RoleUser}, now)
	if err != nil {
		return User{}, err
	}
	return u, tx.Commit()
}

// PruneRegistrations drops approved requests whose link expired and pending
// ones older than keepPending, so neither usernames nor the review list are
// held forever by requests nobody follows up.
func (s *Store) PruneRegistrations(now time.Time, keepPending time.Duration) (int64, error) {
	ms := now.UTC().UnixMilli()
	res, err := s.db.Exec(`DELETE FROM registrations
		WHERE (status = ? AND activation_expires <= ?) OR (status = ? AND created <= ?)`,
		RegApproved, ms, RegPending, ms-keepPending.Milliseconds())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

/* ── password resets ────────────────────────────────────────────────────── */

// CreatePasswordReset stores a reset link for an account and retires any
// earlier one still open, so only the newest link in the inbox works.
func (s *Store) CreatePasswordReset(userID int64, hash string, now, expires time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ms := now.UTC().UnixMilli()
	if _, err := tx.Exec(`UPDATE password_resets SET used = ? WHERE user_id = ? AND used IS NULL`, ms, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO password_resets (hash, user_id, created, expires) VALUES (?,?,?,?)`,
		hash, userID, ms, expires.UTC().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

// ConsumePasswordReset spends a reset link and returns its account. Spending
// is one conditional update, so two requests carrying the same link cannot
// both get through.
func (s *Store) ConsumePasswordReset(hash string, now time.Time) (int64, error) {
	ms := now.UTC().UnixMilli()
	res, err := s.db.Exec(`UPDATE password_resets SET used = ? WHERE hash = ? AND used IS NULL AND expires > ?`, ms, hash, ms)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrNoReset
	}
	var uid int64
	err = s.db.QueryRow(`SELECT user_id FROM password_resets WHERE hash = ?`, hash).Scan(&uid)
	return uid, err
}

// PasswordResetUser returns the account a live reset link belongs to without
// spending it.
func (s *Store) PasswordResetUser(hash string, now time.Time) (int64, error) {
	var uid int64
	err := s.db.QueryRow(`SELECT user_id FROM password_resets WHERE hash = ? AND used IS NULL AND expires > ?`,
		hash, now.UTC().UnixMilli()).Scan(&uid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoReset
	}
	return uid, err
}

// PrunePasswordResets drops spent and expired links.
func (s *Store) PrunePasswordResets(now time.Time) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM password_resets WHERE used IS NOT NULL OR expires <= ?`, now.UTC().UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
