package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// personal are the columns that tie a row to a person, and the value each
// holds for an account.
func personal(u User) map[string]any {
	return map[string]any{"owner": u.Owner(), "user_id": u.ID, "email": u.Email}
}

// fillFor puts a row for u in every table with such a column, whatever else
// the table asks for, and returns the tables. It reads the schema, so a table
// added later is covered by the test without being named in it.
func fillFor(t *testing.T, st *Store, u User, mark string) []string {
	t.Helper()
	rows, err := st.db.Query(`SELECT DISTINCT m.name FROM sqlite_master m JOIN pragma_table_info(m.name) c
		WHERE m.type='table' AND c.name IN ('owner', 'user_id', 'email') AND m.name <> 'users' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	rows.Close()
	who := personal(u)
	for _, tbl := range tables {
		cols, err := st.db.Query(`SELECT name, type, pk FROM pragma_table_info(?)`, tbl)
		if err != nil {
			t.Fatal(err)
		}
		var names, marks []string
		var args []any
		for cols.Next() {
			var name, typ string
			var pk int
			if err := cols.Scan(&name, &typ, &pk); err != nil {
				t.Fatal(err)
			}
			v, mine := who[name]
			if !mine {
				if name == "id" && typ == "INTEGER" {
					continue // its own number
				}
				v = any(u.ID) // distinct per account where a key needs it
				if typ != "INTEGER" && typ != "REAL" {
					v = mark
				}
			}
			names, marks, args = append(names, name), append(marks, "?"), append(args, v)
		}
		cols.Close()
		q := fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`, tbl, strings.Join(names, ","), strings.Join(marks, ","))
		if _, err := st.db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", tbl, err)
		}
	}
	return tables
}

func rowsOf(t *testing.T, st *Store, tbl string, u User) int {
	t.Helper()
	total := 0
	for col, v := range personal(u) {
		var has, n int
		if err := st.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?`, tbl, col).Scan(&has); err != nil {
			t.Fatal(err)
		}
		if has == 0 {
			continue
		}
		if err := st.db.QueryRow(fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s=?`, tbl, col), v).Scan(&n); err != nil {
			t.Fatal(err)
		}
		total += n
	}
	return total
}

// TestDeleteUserErasesOneAccountEverywhere: not a row of the account is left
// in any table that could hold one, nothing of it stays readable in the file,
// and the other account keeps all of its own.
func TestDeleteUserErasesOneAccountEverywhere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	boss, _ := st.CreateUserWith(NewUser{Email: "boss@example.com", PasswordHash: "h", Role: RoleAdmin}, t0)
	gone, _ := st.CreateUserWith(NewUser{Email: "Gone@example.com", PasswordHash: "h", Username: "giden", FirstName: "Gizemli"}, t0)
	tables := fillFor(t, st, gone, "GIDENIN-NOTU")
	fillFor(t, st, boss, "kalan")
	if len(tables) < 20 {
		t.Fatalf("yalnız %d tablo bulundu: %v", len(tables), tables)
	}
	for _, tbl := range tables {
		if rowsOf(t, st, tbl, gone) == 0 {
			t.Fatalf("%s doldurulamadı", tbl)
		}
	}
	st.AddOutbox(t, "GIDENIN-NOTU", "gidene mesaj")
	st.AddOutbox(t, "kalan", "kalana mesaj")

	if err := st.DeleteUser(context.Background(), gone.ID, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UserByID(gone.ID); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("hesap duruyor: %v", err)
	}
	for _, tbl := range tables {
		want := 0
		if tbl == "auth_events" {
			want = 1 // the nameless "account_deleted" line
		}
		if n := rowsOf(t, st, tbl, gone); n != want {
			t.Errorf("%s: silinen hesabın %d satırı kaldı", tbl, n)
		}
		if rowsOf(t, st, tbl, boss) == 0 {
			t.Errorf("%s: öteki hesabın satırı da silindi", tbl)
		}
	}
	var waiting string
	if err := st.db.QueryRow(`SELECT GROUP_CONCAT(text) FROM notify_outbox`).Scan(&waiting); err != nil || waiting != "kalana mesaj" {
		t.Errorf("bekleyen mesajlar: %q %v", waiting, err)
	}
	ev, _ := st.AuthEvents(1)
	if len(ev) != 1 || ev[0].Kind != "account_deleted" || ev[0].UserID != gone.ID || ev[0].Email != "" || ev[0].IP != "" {
		t.Errorf("günlük satırı: %+v", ev)
	}

	st.Close() // moves the write-ahead log into the file
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"GIDENIN-NOTU", "gone@example.com", "Gizemli", "gidene mesaj"} {
		if bytes.Contains(raw, []byte(s)) {
			t.Errorf("dosyada hâlâ okunuyor: %q", s)
		}
	}
}

func (s *Store) AddOutbox(t *testing.T, chat, text string) {
	t.Helper()
	if _, err := s.db.Exec(`INSERT INTO notify_outbox (chat, text, created, next_at) VALUES (?,?,0,0)`, chat, text); err != nil {
		t.Fatal(err)
	}
}

// TestDeleteUserSharedChat: two accounts on one chat; the messages waiting
// for it are still the other one's.
func TestDeleteUserSharedChat(t *testing.T) {
	st := open(t)
	a, _ := st.CreateUser("a@example.com", "h", t0)
	b, _ := st.CreateUser("b@example.com", "h", t0)
	st.LinkTelegram(a.Owner(), "77", "A", t0)
	st.LinkTelegram(b.Owner(), "77", "A", t0)
	st.AddOutbox(t, "77", "bekleyen")
	if err := st.DeleteUser(context.Background(), a.ID, t0); err != nil {
		t.Fatal(err)
	}
	var n int
	st.db.QueryRow(`SELECT COUNT(*) FROM notify_outbox`).Scan(&n)
	if _, ok, _ := st.TelegramLinkOf(b.Owner()); n != 1 || !ok {
		t.Fatalf("öteki hesabın sohbeti bozuldu: %d mesaj, bağlı %v", n, ok)
	}
}

// TestDeletedNumberIsNotGivenOut: the newest account deleted, the next one
// must not become its owner key.
func TestDeletedNumberIsNotGivenOut(t *testing.T) {
	st := open(t)
	st.CreateUser("a@example.com", "h", t0)
	last, _ := st.CreateUser("b@example.com", "h", t0)
	if err := st.DeleteUser(context.Background(), last.ID, t0); err != nil {
		t.Fatal(err)
	}
	next, err := st.CreateUser("b@example.com", "h", t0)
	if err != nil {
		t.Fatalf("silinen adresle yeniden kayıt: %v", err)
	}
	if next.ID <= last.ID {
		t.Fatalf("numara yeniden verildi: %d, silinen %d", next.ID, last.ID)
	}
	if u, err := st.UserByID(next.ID); err != nil || u.Email != "b@example.com" {
		t.Fatalf("dönen numara kayıttaki değil: %+v %v", u, err)
	}
}

func TestDeleteUserRefusals(t *testing.T) {
	st := open(t)
	boss, _ := st.CreateUserWith(NewUser{Email: "boss@example.com", PasswordHash: "h", Role: RoleAdmin}, t0)
	st.AddWatch(boss.Owner(), "binance:BTCUSDT")
	if err := st.DeleteUser(context.Background(), boss.ID, t0); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("tek yönetici: %v", err)
	}
	if rowsOf(t, st, "watchlist", boss) != 1 {
		t.Fatal("reddedilen silme veri götürdü")
	}
	if err := st.DeleteUser(context.Background(), 99, t0); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("olmayan hesap: %v", err)
	}
	// With a second administrator the first can go; the sign-ups they
	// decided on no longer name them.
	st.CreateUserWith(NewUser{Email: "two@example.com", PasswordHash: "h", Role: RoleAdmin}, t0)
	st.LogAuthEvent(AuthEvent{Time: t0, Email: "x@example.com", Kind: "signup_approved", Agent: "onaylayan: " + boss.Email})
	if err := st.DeleteUser(context.Background(), boss.ID, t0); err != nil {
		t.Fatal(err)
	}
	ev, _ := st.AuthEvents(10)
	for _, e := range ev {
		if strings.Contains(e.Agent, boss.Email) {
			t.Fatalf("günlükte adı duruyor: %+v", e)
		}
	}
}

// ClearOwner is for the sample account; an account goes through DeleteUser.
func TestClearOwnerRefusesAnAccount(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, o := range []string{"guest", "user:1"} {
		if err := st.AddWatch(o, "binance:BTCUSDT"); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.ClearOwner("user:1"); err == nil {
		t.Error("bir hesabın kayıtları silindi")
	}
	if err := st.ClearOwner("guest"); err != nil {
		t.Fatal(err)
	}
	mine, _ := st.Watchlist("user:1")
	theirs, _ := st.Watchlist("guest")
	if len(mine) != 1 || len(theirs) != 0 {
		t.Fatalf("hesap %d, örnek %d satır", len(mine), len(theirs))
	}
}
