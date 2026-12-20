package store

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// A database from before activity was kept gets the days its sign-in log
// knows, once.
func TestActivityStartsFromTheSignInLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 5, 21, 30, 0, 0, time.UTC) // 6 Dec in Turkey
	u, err := st.CreateUser("a@example.com", "x", at)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []AuthEvent{{Time: at, UserID: u.ID, Kind: "login_ok"}, {Time: at.Add(time.Hour), UserID: u.ID, Kind: "login_ok"},
		{Time: at.AddDate(0, 0, 3), UserID: u.ID, Kind: "login_fail"}, {Time: at, UserID: 99, Kind: "login_ok"}} {
		st.LogAuthEvent(e)
	}
	if _, err := st.db.Exec(`DELETE FROM migrations WHERE name='activity-from-sign-ins'`); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if st, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	days, err := st.Activity()
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 || !slices.Equal(days[u.Owner()], []string{"2026-12-06"}) {
		t.Fatalf("günler: %v", days)
	}
}
