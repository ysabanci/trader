package store

import (
	"database/sql"
	"errors"
	"time"
)

// telegramSchema holds the Telegram chats accounts linked for their own
// messages, and the short-lived codes that link them. A code goes to the bot
// in a t.me link; the bot reads it back from the chat that opened the link,
// and that chat is the account's from then on.
const telegramSchema = `
CREATE TABLE IF NOT EXISTS telegram_links (
  owner  TEXT PRIMARY KEY,
  chat   TEXT NOT NULL,
  name   TEXT NOT NULL DEFAULT '',
  linked INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS telegram_codes (
  code    TEXT PRIMARY KEY,
  owner   TEXT NOT NULL,
  expires INTEGER NOT NULL
);
`

// TelegramLink is an account's linked chat.
type TelegramLink struct {
	Chat   string    `json:"-"`
	Name   string    `json:"name"`
	Linked time.Time `json:"linked"`
}

// NewTelegramCode records code as owner's, until expires. An account has one
// code at a time: asking again replaces the one before.
func (s *Store) NewTelegramCode(owner, code string, expires time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM telegram_codes WHERE owner=? OR expires < ?`, owner, time.Now().UnixMilli()); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO telegram_codes (code, owner, expires) VALUES (?,?,?)`,
		code, owner, expires.UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

// TakeTelegramCode returns the account code links and uses it up; ok is false
// for a code unknown or past its time.
func (s *Store) TakeTelegramCode(code string, now time.Time) (owner string, ok bool, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()
	var expires int64
	err = tx.QueryRow(`SELECT owner, expires FROM telegram_codes WHERE code=?`, code).Scan(&owner, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if _, err := tx.Exec(`DELETE FROM telegram_codes WHERE code=?`, code); err != nil {
		return "", false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	if now.UnixMilli() > expires {
		return "", false, nil
	}
	return owner, true, nil
}

// LinkTelegram makes chat owner's, replacing one linked before.
func (s *Store) LinkTelegram(owner, chat, name string, now time.Time) error {
	_, err := s.db.Exec(`INSERT INTO telegram_links (owner, chat, name, linked) VALUES (?,?,?,?)
		ON CONFLICT (owner) DO UPDATE SET chat=excluded.chat, name=excluded.name, linked=excluded.linked`,
		owner, chat, name, now.UnixMilli())
	return err
}

// TelegramLinkOf returns owner's linked chat; ok is false when there is none.
func (s *Store) TelegramLinkOf(owner string) (TelegramLink, bool, error) {
	var l TelegramLink
	var ms int64
	err := s.db.QueryRow(`SELECT chat, name, linked FROM telegram_links WHERE owner=?`, owner).Scan(&l.Chat, &l.Name, &ms)
	if errors.Is(err, sql.ErrNoRows) {
		return TelegramLink{}, false, nil
	}
	if err != nil {
		return TelegramLink{}, false, err
	}
	l.Linked = time.UnixMilli(ms).UTC()
	return l, true, nil
}

// UnlinkTelegram removes owner's chat.
func (s *Store) UnlinkTelegram(owner string) error {
	_, err := s.db.Exec(`DELETE FROM telegram_links WHERE owner=?`, owner)
	return err
}

// UnlinkTelegramChat removes chat from every account that linked it, for a
// /stop sent from it; it returns those accounts.
// TelegramOwnerOfChat is the account a chat is linked to. A chat can be
// linked to more than one (the same person with two accounts); the bot acts
// for the one linked last.
func (s *Store) TelegramOwnerOfChat(chat string) (string, bool, error) {
	var owner string
	err := s.db.QueryRow(`SELECT owner FROM telegram_links WHERE chat=? ORDER BY linked DESC LIMIT 1`, chat).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return owner, true, nil
}

func (s *Store) UnlinkTelegramChat(chat string) ([]string, error) {
	rows, err := s.db.Query(`DELETE FROM telegram_links WHERE chat=? RETURNING owner`, chat)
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

// TelegramLinkedOwners lists the accounts with a linked chat.
func (s *Store) TelegramLinkedOwners() ([]string, error) {
	rows, err := s.db.Query(`SELECT owner FROM telegram_links ORDER BY owner`)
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
