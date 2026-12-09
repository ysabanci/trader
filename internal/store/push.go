package store

import (
	"database/sql"
	"errors"
	"time"
)

// pushSchema holds the browsers that asked for this server's notifications
// — a phone's home-screen app, a desktop browser — and the server's own VAPID
// key they subscribed with.
//
// A subscription belongs to the account, and follows the browser's current
// session: the one it was made in, then whichever the browser signs in with
// next (MovePushSubs) or opens the panel in (ClaimPushSub). A session that
// only runs out (a day idle) keeps it — the point is a phone whose app stays
// closed — but ending one on purpose drops it: signing out of that browser,
// signing out everywhere else, a new password (users.go). A phone handed on
// after signing out does not keep showing the last account's alerts, and an
// intruder thrown out stops reading them.
const pushSchema = `
CREATE TABLE IF NOT EXISTS push_subs (
  endpoint TEXT PRIMARY KEY,
  owner    TEXT NOT NULL,
  session  TEXT NOT NULL,
  p256dh   BLOB NOT NULL,
  auth     BLOB NOT NULL,
  origin   TEXT NOT NULL DEFAULT '',
  agent    TEXT NOT NULL DEFAULT '',
  created  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS push_subs_owner ON push_subs (owner);
CREATE TABLE IF NOT EXISTS push_key (
  id      INTEGER PRIMARY KEY CHECK (id = 1),
  pkcs8   BLOB NOT NULL,
  created INTEGER NOT NULL
);
`

// PushSub is one browser's subscription.
type PushSub struct {
	Endpoint string
	P256dh   []byte
	Auth     []byte
	Origin   string // the page's origin, which signs the messages to it
	Agent    string
	Created  time.Time
}

// MaxPushSubs is how many browsers one account keeps: a new one past it
// replaces the account's oldest.
const MaxPushSubs = 10

// AddPushSub records a subscription made in session. A browser's endpoint
// is its own: one already known moves to this account and session.
func (s *Store) AddPushSub(owner, session string, p PushSub) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO push_subs (endpoint, owner, session, p256dh, auth, origin, agent, created)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(endpoint) DO UPDATE SET owner=excluded.owner, session=excluded.session, p256dh=excluded.p256dh,
		  auth=excluded.auth, origin=excluded.origin, agent=excluded.agent, created=excluded.created`,
		p.Endpoint, owner, session, p.P256dh, p.Auth, p.Origin, p.Agent, p.Created.UTC().UnixMilli()); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM push_subs WHERE owner=? AND endpoint NOT IN
		(SELECT endpoint FROM push_subs WHERE owner=? ORDER BY created DESC, endpoint LIMIT ?)`, owner, owner, MaxPushSubs); err != nil {
		return err
	}
	return tx.Commit()
}

// PushSubsOf lists owner's subscriptions, oldest first.
func (s *Store) PushSubsOf(owner string) ([]PushSub, error) {
	rows, err := s.db.Query(`SELECT endpoint, p256dh, auth, origin, agent, created
		FROM push_subs WHERE owner=? ORDER BY created, endpoint`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PushSub
	for rows.Next() {
		var p PushSub
		var ms int64
		if err := rows.Scan(&p.Endpoint, &p.P256dh, &p.Auth, &p.Origin, &p.Agent, &ms); err != nil {
			return nil, err
		}
		p.Created = time.UnixMilli(ms).UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

// PushOwners lists the accounts with a subscription.
func (s *Store) PushOwners() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT owner FROM push_subs ORDER BY owner`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var o string
		if err := rows.Scan(&o); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ClaimPushSub reports whether endpoint is owner's, and if it is binds it
// to session: the page asks about the browser it runs in, in the session it
// runs in.
func (s *Store) ClaimPushSub(owner, endpoint, session string) (bool, error) {
	res, err := s.db.Exec(`UPDATE push_subs SET session=? WHERE owner=? AND endpoint=?`, session, owner, endpoint)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// MovePushSubs hands owner's subscriptions in session from to session to: a
// browser signing in again replaces its session, and its notifications stay
// on. Another account's stay behind, to go with the old session.
func (s *Store) MovePushSubs(from, to, owner string) error {
	_, err := s.db.Exec(`UPDATE push_subs SET session=? WHERE session=? AND owner=?`, to, from, owner)
	return err
}

// DeletePushSub removes one of owner's subscriptions.
func (s *Store) DeletePushSub(owner, endpoint string) error {
	_, err := s.db.Exec(`DELETE FROM push_subs WHERE owner=? AND endpoint=?`, owner, endpoint)
	return err
}

// ForgetPushEndpoint removes a subscription its push service no longer
// knows, whoever it belonged to.
func (s *Store) ForgetPushEndpoint(endpoint string) error {
	_, err := s.db.Exec(`DELETE FROM push_subs WHERE endpoint=?`, endpoint)
	return err
}

// PushKey returns the server's VAPID key, made with make the first time. Two
// starts racing keep the first key written.
func (s *Store) PushKey(make func() ([]byte, error)) ([]byte, error) {
	var der []byte
	err := s.db.QueryRow(`SELECT pkcs8 FROM push_key WHERE id=1`).Scan(&der)
	if err == nil {
		return der, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	fresh, err := make()
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(`INSERT OR IGNORE INTO push_key (id, pkcs8, created) VALUES (1, ?, ?)`, fresh, time.Now().UTC().UnixMilli()); err != nil {
		return nil, err
	}
	err = s.db.QueryRow(`SELECT pkcs8 FROM push_key WHERE id=1`).Scan(&der)
	return der, err
}
