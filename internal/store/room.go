package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// What one account may keep. Each is far past what a person draws, saves or
// writes down in years: they are there because every account shares one disk,
// and its daily copies.
const (
	MaxDrawings      = 2000
	MaxDrawingBytes  = 20 << 20 // together
	MaxSnapshots     = 400
	MaxSnapshotBytes = 60 << 20 // together, their pictures too
	MaxJournalTrades = 20000
	MaxProps         = 200
	MaxLedgerTrades  = 20000
)

// FullError answers a write that would take an account past one of them. Its
// text is for the person; the server sends it as a 409.
type FullError struct{ msg string }

func (e *FullError) Error() string { return e.msg }

func full(format string, args ...any) error { return &FullError{fmt.Sprintf(format, args...)} }

// room reports whether owner may add rows rows of bytes bytes in all to table.
// size is the SQL for one row's bytes, "" when only rows are counted; except
// leaves one row out by its id, the one being written over. what names the rows
// to the person: "çizim", "kayıtlı grafik".
func (s *Store) room(table, size, owner, except string, rows, maxRows int, bytes, maxBytes int64, what string) error {
	sum := "0"
	if size != "" {
		sum = "COALESCE(SUM(" + size + "),0)"
	}
	var n int
	var held int64
	err := s.db.QueryRow(`SELECT COUNT(*), `+sum+` FROM `+table+` WHERE owner=? AND id<>?`, owner, except).Scan(&n, &held)
	if err != nil {
		return err
	}
	if n+rows > maxRows {
		return full("Bir hesapta en fazla %d %s saklanabilir. Yer açmak için eskilerden sil.", maxRows, what)
	}
	if size != "" && held+bytes > maxBytes {
		return full("%d MB'lık %s yerin doldu. Yer açmak için eskilerden sil.", maxBytes>>20, what)
	}
	return nil
}

// HasCandles reports whether any candle of ref, "provider:SYMBOL", is stored.
func (s *Store) HasCandles(ref string) (bool, error) {
	provider, symbol, _ := strings.Cut(ref, ":")
	var one int
	err := s.db.QueryRow(`SELECT 1 FROM candles WHERE provider=? AND symbol=? LIMIT 1`, provider, symbol).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// LoginAddresses returns the addresses userID signed in from since the given
// moment, newest first. A password guessed from elsewhere must not keep the
// owner out of an account at home (server/session.go).
func (s *Store) LoginAddresses(userID int64, since time.Time, limit int) ([]string, error) {
	rows, err := s.db.Query(`SELECT ip FROM auth_events WHERE ts>=? AND user_id=? AND kind='login_ok' AND ip<>''
		GROUP BY ip ORDER BY MAX(ts) DESC LIMIT ?`, since.UTC().UnixMilli(), userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var ip string
		if err := rows.Scan(&ip); err != nil {
			return nil, err
		}
		out = append(out, ip)
	}
	return out, rows.Err()
}
