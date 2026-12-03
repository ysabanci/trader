package store

import (
	"path/filepath"
	"testing"
	"time"
)

// TestOutboxKeepsMessagesAcrossARestart: what was put off is due again at
// its time, in order, and still there after the database is reopened.
func TestOutboxKeepsMessagesAcrossARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	box := st.Outbox()
	t0 := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	box.Put("private", "birinci", t0)
	box.Put("group", "ikinci", t0.Add(time.Second))
	due, _ := box.Due(t0.Add(2*time.Second), 10)
	if len(due) != 2 || due[0].Text != "birinci" || due[1].To != "group" || !due[0].Created.Equal(t0) {
		t.Fatalf("sıra: %+v", due)
	}
	box.Later(due[0].ID, t0.Add(time.Minute), 1, "http 502")
	if due, _ = box.Due(t0.Add(2*time.Second), 10); len(due) != 1 || due[0].Text != "ikinci" {
		t.Fatalf("ertelenen hâlâ zamanında: %+v", due)
	}
	box.Done(due[0].ID)
	st.Close()

	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	due, _ = st.Outbox().Due(t0.Add(2*time.Minute), 10)
	if len(due) != 1 || due[0].Text != "birinci" || due[0].Attempts != 1 {
		t.Fatalf("yeniden açılınca: %+v", due)
	}
}
