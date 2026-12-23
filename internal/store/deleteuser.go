package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrLastAdmin refuses to delete the only administrator: nobody would be left
// to review sign-ups, and no page can make a new one.
var ErrLastAdmin = errors.New("tek yönetici hesabı silinemez; önce başka bir hesabı yönetici yap")

// DeleteUser erases an account and everything filed under it, all or nothing.
// What stays is the account's number and when it went (deleted_accounts and
// one nameless line in the sign-in log): the number must not be given to
// anyone else, and nothing in it says who it was.
//
// The personal tables are read from the schema — every one with an owner
// column — rather than listed here, so a table added later cannot be missed.
//
// Copies in older backups go as those backups do. A database restored from
// one of them has the account again and it has to be deleted again (README,
// "Yedekler").
func (s *Store) DeleteUser(ctx context.Context, id int64, now time.Time) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// SQLite only marks a deleted row's space as free; its text would stay
	// readable in the file until something is written over it. For this
	// connection, while it deletes, the space is zeroed instead.
	if _, err := conn.ExecContext(ctx, `PRAGMA secure_delete=ON`); err != nil {
		return err
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA secure_delete=OFF`)

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var email, role string
	err = tx.QueryRow(`SELECT email, role FROM users WHERE id=?`, id).Scan(&email, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}
	if role == RoleAdmin {
		var others int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE role=? AND id<>?`, RoleAdmin, id).Scan(&others); err != nil {
			return err
		}
		if others == 0 {
			return ErrLastAdmin
		}
	}

	tables, err := ownerTables(tx)
	if err != nil {
		return err
	}
	own, ms := OwnerKey(id), now.UTC().UnixMilli()
	type stmt struct {
		q    string
		args []any
	}
	// Messages still waiting for the account's chat, before the link that
	// says which chat it is — unless another account shares the chat.
	stmts := []stmt{{`DELETE FROM notify_outbox WHERE chat IN (SELECT chat FROM telegram_links WHERE owner=?)
		AND chat NOT IN (SELECT chat FROM telegram_links WHERE owner<>?)`, []any{own, own}}}
	for _, t := range tables {
		stmts = append(stmts, stmt{fmt.Sprintf(`DELETE FROM %q WHERE owner=?`, t), []any{own}})
	}
	stmts = append(stmts,
		stmt{`DELETE FROM sessions WHERE user_id=?`, []any{id}},
		stmt{`DELETE FROM password_resets WHERE user_id=?`, []any{id}},
		stmt{`DELETE FROM registrations WHERE email=?`, []any{email}},
		stmt{`DELETE FROM auth_events WHERE user_id=? OR email=?`, []any{id, email}},
		// An administrator's address also stands in the lines of the
		// sign-ups they decided on.
		stmt{`UPDATE auth_events SET agent=REPLACE(agent, ?, 'silinmiş hesap') WHERE INSTR(agent, ?) > 0`, []any{email, email}},
		stmt{`DELETE FROM users WHERE id=?`, []any{id}},
		stmt{`INSERT INTO deleted_accounts (id, at) VALUES (?, ?)`, []any{id, ms}},
		stmt{`INSERT INTO auth_events (ts, user_id, kind) VALUES (?, ?, 'account_deleted')`, []any{ms, id}},
	)
	for _, st := range stmts {
		if _, err := tx.Exec(st.q, st.args...); err != nil {
			return fmt.Errorf("%s: %w", st.q, err)
		}
	}
	return tx.Commit()
}

// ClearOwner erases everything filed under owner, which must not be an
// account's: those go through DeleteUser. The sample account's rows are
// replaced with it.
func (s *Store) ClearOwner(owner string) error {
	if owner == "" || strings.HasPrefix(owner, "user:") {
		return fmt.Errorf("bir hesabın kayıtları böyle silinmez: %q", owner)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tables, err := ownerTables(tx)
	if err != nil {
		return err
	}
	for _, t := range tables {
		if _, err := tx.Exec(fmt.Sprintf(`DELETE FROM %q WHERE owner=?`, t), owner); err != nil {
			return fmt.Errorf("%s: %w", t, err)
		}
	}
	return tx.Commit()
}

// GuestPrefix begins the owner of a visitor's own passing account.
const GuestPrefix = "guest:"

// ClearGuests deletes every visitor's passing account. Their sessions are kept
// in memory, so none outlives the service: it is called as that starts.
func (s *Store) ClearGuests() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tables, err := ownerTables(tx)
	if err != nil {
		return err
	}
	for _, t := range tables {
		if _, err := tx.Exec(fmt.Sprintf(`DELETE FROM %q WHERE owner >= ? AND owner < ?`, t), GuestPrefix, "guest;"); err != nil {
			return fmt.Errorf("%s: %w", t, err)
		}
	}
	return tx.Commit()
}

// OwnerRows is how many rows are filed under owner, over every table.
func (s *Store) OwnerRows(owner string) (n int, err error) {
	s.ownedOnce.Do(func() { s.owned, err = ownerTables(s.db) })
	if err != nil || len(s.owned) == 0 {
		return 0, fmt.Errorf("sahipli tablolar okunamadı: %w", err)
	}
	parts := make([]string, len(s.owned))
	args := make([]any, len(s.owned))
	for i, t := range s.owned {
		parts[i], args[i] = fmt.Sprintf("(SELECT COUNT(*) FROM %q WHERE owner=?)", t), owner
	}
	return n, s.db.QueryRow("SELECT "+strings.Join(parts, "+"), args...).Scan(&n)
}

// ownerTables names every table with an owner column.
func ownerTables(q querier) ([]string, error) {
	rows, err := q.Query(`SELECT m.name FROM sqlite_master m JOIN pragma_table_info(m.name) c
		WHERE m.type='table' AND c.name='owner' ORDER BY m.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
