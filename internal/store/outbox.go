package store

import (
	"time"

	"trader/internal/notify"
)

// outboxSchema keeps the Telegram messages that have not gone out yet, so a
// restart, a dropped connection or a rate limit delays one instead of losing
// it (notify.Outbox). Times are Unix milliseconds.
const outboxSchema = `
CREATE TABLE IF NOT EXISTS notify_outbox (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  chat       TEXT NOT NULL,
  text       TEXT NOT NULL,
  created    INTEGER NOT NULL,
  next_at    INTEGER NOT NULL,
  attempts   INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS notify_outbox_due ON notify_outbox (next_at, id);
`

// Outbox is the database's notify.Outbox.
func (s *Store) Outbox() notify.Outbox { return outbox{s} }

type outbox struct{ s *Store }

func (o outbox) Put(to, text string, created time.Time) error {
	var n int
	if err := o.s.db.QueryRow(`SELECT COUNT(*) FROM notify_outbox`).Scan(&n); err != nil {
		return err
	}
	if n >= notify.OutboxLimit {
		return notify.ErrOutboxFull
	}
	ms := created.UnixMilli()
	_, err := o.s.db.Exec(`INSERT INTO notify_outbox (chat, text, created, next_at) VALUES (?, ?, ?, ?)`, to, text, ms, ms)
	return err
}

func (o outbox) Due(now time.Time, limit int) ([]notify.Pending, error) {
	rows, err := o.s.db.Query(`SELECT id, chat, text, created, attempts FROM notify_outbox WHERE next_at <= ? ORDER BY id LIMIT ?`, now.UnixMilli(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []notify.Pending
	for rows.Next() {
		var p notify.Pending
		var created int64
		if err := rows.Scan(&p.ID, &p.To, &p.Text, &created, &p.Attempts); err != nil {
			return nil, err
		}
		p.Created = time.UnixMilli(created)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (o outbox) Done(id int64) error {
	_, err := o.s.db.Exec(`DELETE FROM notify_outbox WHERE id = ?`, id)
	return err
}

func (o outbox) Later(id int64, next time.Time, attempts int, lastErr string) error {
	if len(lastErr) > 500 {
		lastErr = lastErr[:500]
	}
	_, err := o.s.db.Exec(`UPDATE notify_outbox SET next_at = ?, attempts = ?, last_error = ? WHERE id = ?`, next.UnixMilli(), attempts, lastErr, id)
	return err
}
