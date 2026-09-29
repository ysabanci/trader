package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func reg(username, email string) Registration {
	return Registration{Username: username, FirstName: "Ali", LastName: "Veli", Email: email, PasswordHash: "$argon2id$x", IP: "1.2.3.4", Agent: "test"}
}

// TestUsersMigrationMakesExistingAccountsAdmin opens a database in the shape
// the previous release left — users without profile columns — and checks the
// operator's account comes out as admin with its data intact.
func TestUsersMigrationMakesExistingAccountsAdmin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT NOT NULL UNIQUE COLLATE NOCASE,
		password TEXT NOT NULL, created INTEGER NOT NULL, pw_changed INTEGER NOT NULL);
		INSERT INTO users VALUES (1, 'yigit@example.com', '$argon2id$x', 1, 1);`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("eski şema açılamadı: %v", err)
	}
	defer st.Close()
	u, err := st.UserByEmail("yigit@example.com")
	if err != nil || !u.IsAdmin() || u.PasswordHash != "$argon2id$x" {
		t.Fatalf("göç sonrası hesap: %+v %v", u, err)
	}
	if err := st.SchemaCheck(); err != nil {
		t.Fatalf("şema denetimi: %v", err)
	}
	// A second open must not promote anyone else.
	st.CreateUser("sonra@example.com", "h", t0)
	st.Close()
	st2, _ := Open(path)
	defer st2.Close()
	if later, _ := st2.UserByEmail("sonra@example.com"); later.IsAdmin() {
		t.Fatal("sonradan açılan hesap da yönetici yapıldı")
	}
}

func TestUsernamesAreReservedAcrossRequestsAndAccounts(t *testing.T) {
	st := open(t)
	if _, err := st.CreateRegistration(reg("Ali_Veli", "a@example.com"), t0); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateRegistration(reg("ali_veli", "b@example.com"), t0); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("aynı ad (büyük/küçük harf farkıyla) iki başvuruda: %v", err)
	}
	u, _ := st.CreateUser("x@example.com", "h", t0)
	st.SetProfile(u.ID, "hesapta", "", "")
	if _, err := st.CreateRegistration(reg("HESAPTA", "c@example.com"), t0); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("hesaba ait ad başvuruda kabul edildi: %v", err)
	}
	for _, name := range []string{"ALI_VELI", "Hesapta"} {
		if taken, _ := st.UsernameTaken(name); !taken {
			t.Fatalf("%s alınmış görünmüyor", name)
		}
	}
	if taken, _ := st.UsernameTaken("bos_ad"); taken {
		t.Fatal("boş ad alınmış görünüyor")
	}
}

func TestApproveActivateLifecycle(t *testing.T) {
	st := open(t)
	id1, _ := st.CreateRegistration(reg("ali", "ali@example.com"), t0)
	id2, _ := st.CreateRegistration(reg("sahte_ali", "ALI@example.com"), t0.Add(time.Minute)) // same address, someone else
	list, _ := st.PendingRegistrations()
	if len(list) != 2 || list[0].SameEmail != 1 {
		t.Fatalf("bekleyenler ya da aynı-adres uyarısı: %+v", list)
	}

	// Only pending can be approved, and only once.
	if err := st.ApproveRegistration(id1, "h1", t0, t0.Add(7*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := st.ApproveRegistration(id1, "h1b", t0, t0.Add(time.Hour)); !errors.Is(err, ErrNoRegistration) {
		t.Fatal("onaylanmış başvuru ikinci kez onaylandı")
	}
	if err := st.RejectRegistration(id1); !errors.Is(err, ErrNoRegistration) {
		t.Fatal("onaylanmış başvuru reddedilebildi")
	}
	if n, _ := st.CountPending(); n != 1 {
		t.Fatalf("bekleyen sayısı %d", n)
	}

	if _, err := st.ActivateRegistration("uydurma", t0); !errors.Is(err, ErrNoRegistration) {
		t.Fatal("uydurma bağlantı kabul edildi")
	}
	if _, err := st.ActivateRegistration("h1", t0.Add(8*24*time.Hour)); !errors.Is(err, ErrNoRegistration) {
		t.Fatal("süresi dolan bağlantı kabul edildi")
	}
	u, err := st.ActivateRegistration("h1", t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if u.Username != "ali" || u.FirstName != "Ali" || u.Role != RoleUser || u.IsAdmin() {
		t.Fatalf("oluşan hesap: %+v", u)
	}
	// The other request for the same address is gone, and its name is free.
	if _, err := st.RegistrationByID(id2); !errors.Is(err, ErrNoRegistration) {
		t.Fatal("aynı adresli diğer başvuru temizlenmedi")
	}
	if taken, _ := st.UsernameTaken("sahte_ali"); taken {
		t.Fatal("temizlenen başvurunun adı hâlâ ayrılmış")
	}
	if _, err := st.ActivateRegistration("h1", t0.Add(time.Hour)); !errors.Is(err, ErrNoRegistration) {
		t.Fatal("bağlantı ikinci kez kullanıldı")
	}
	if got, _ := st.UserByLogin("ALI"); got.ID != u.ID {
		t.Fatal("kullanıcı adıyla bulunamadı")
	}
	if got, _ := st.UserByLogin("Ali@Example.com"); got.ID != u.ID {
		t.Fatal("e-postayla bulunamadı")
	}
}

func TestRejectFreesTheUsername(t *testing.T) {
	st := open(t)
	id, _ := st.CreateRegistration(reg("istenmeyen", "x@example.com"), t0)
	if err := st.RejectRegistration(id); err != nil {
		t.Fatal(err)
	}
	if taken, _ := st.UsernameTaken("istenmeyen"); taken {
		t.Fatal("reddedilen başvurunun adı serbest kalmadı")
	}
}

func TestPruneRegistrations(t *testing.T) {
	st := open(t)
	old, _ := st.CreateRegistration(reg("eski", "e@example.com"), t0)
	st.CreateRegistration(reg("yeni", "y@example.com"), t0.Add(29*24*time.Hour))
	appr, _ := st.CreateRegistration(reg("onayli", "o@example.com"), t0)
	st.ApproveRegistration(appr, "hx", t0, t0.Add(7*24*time.Hour))
	n, _ := st.PruneRegistrations(t0.Add(31*24*time.Hour), 30*24*time.Hour)
	if n != 2 {
		t.Fatalf("budama %d sildi, 2 bekleniyordu", n)
	}
	if _, err := st.RegistrationByID(old); !errors.Is(err, ErrNoRegistration) {
		t.Fatal("30 günlük bekleyen silinmedi")
	}
}

func TestPasswordResetLinks(t *testing.T) {
	st := open(t)
	u, _ := st.CreateUser("a@example.com", "h", t0)
	st.CreatePasswordReset(u.ID, "r1", t0, t0.Add(30*time.Minute))
	st.CreatePasswordReset(u.ID, "r2", t0.Add(time.Minute), t0.Add(31*time.Minute))
	if _, err := st.ConsumePasswordReset("r1", t0.Add(2*time.Minute)); !errors.Is(err, ErrNoReset) {
		t.Fatal("yenisi istenince eski bağlantı geçersiz olmadı")
	}
	if _, err := st.ConsumePasswordReset("r2", t0.Add(40*time.Minute)); !errors.Is(err, ErrNoReset) {
		t.Fatal("süresi dolan bağlantı kabul edildi")
	}
	st.CreatePasswordReset(u.ID, "r3", t0, t0.Add(30*time.Minute))
	if uid, err := st.ConsumePasswordReset("r3", t0.Add(time.Minute)); err != nil || uid != u.ID {
		t.Fatalf("geçerli bağlantı: %d %v", uid, err)
	}
	if _, err := st.ConsumePasswordReset("r3", t0.Add(time.Minute)); !errors.Is(err, ErrNoReset) {
		t.Fatal("bağlantı iki kez kullanıldı")
	}
}
