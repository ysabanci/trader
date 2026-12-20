package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"trader/internal/store"
)

func TestSecondWeek(t *testing.T) {
	created := time.Date(2026, 12, 1, 22, 30, 0, 0, time.UTC) // 2 Dec in Turkey
	on := func(d int) time.Time { return time.Date(2026, 12, d, 12, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		name string
		now  time.Time
		days []string
		want string
	}{
		{"ilk hafta", on(5), []string{"2026-12-02", "2026-12-05"}, weekWait},
		{"altıncı gün sayılmaz", on(20), []string{"2026-12-08"}, weekNo},
		{"yedinci gün sayılır", on(9), []string{"2026-12-09"}, weekYes},
		{"on üçüncü gün sayılır", on(20), []string{"2026-12-15"}, weekYes},
		{"on dördüncü gün geç", on(20), []string{"2026-12-16"}, weekNo},
		{"ikinci hafta bitmedi", on(15), []string{"2026-12-02"}, weekWait},
		{"hiç gelmedi", on(16), nil, weekNo},
	} {
		if got := secondWeek(created, c.now, c.days); got != c.want {
			t.Errorf("%s: %s, beklenen %s", c.name, got, c.want)
		}
	}
}

// A day here is a request made with a session; the table is the
// administrator's alone, and counts the sample account's openings.
func TestReturnsFollowTheDays(t *testing.T) {
	e := newAuthEnv(t)
	e.srv.guestReady.Store(true)
	users, _ := e.st.Users()
	if err := e.st.SetRole(users[0].ID, store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	_, c := e.login(reqOpts{https: true})
	get := func() (int, map[string]any) {
		w := e.do("GET", "/api/admin/returns", reqOpts{cookie: c, https: true})
		var v map[string]any
		json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	get()
	e.clock = e.clock.Add(20 * time.Hour) // past midnight in Turkey, the session still open
	e.guest("198.51.100.7")
	e.guest("198.51.100.7")
	st, v := get()
	if st != 200 {
		t.Fatalf("%d %v", st, v)
	}
	a := v["accounts"].([]any)[0].(map[string]any)
	days := a["days"].([]any)
	if len(days) != activityShown || days[activityShown-1] != true || days[activityShown-2] != true || days[activityShown-3] != false {
		t.Errorf("günler %v", days)
	}
	if a["last"] != v["today"] || a["week2"] != weekWait {
		t.Errorf("son geliş %v, bugün %v, ikinci hafta %v", a["last"], v["today"], a["week2"])
	}
	if g := v["guests"].(map[string]any); g["week"] != 2.0 {
		t.Errorf("misafir sayısı %v", g)
	}
	_, gc := e.guest("198.51.100.9")
	if w := e.do("GET", "/api/admin/returns", reqOpts{cookie: gc, https: true}); w.Code != http.StatusForbidden {
		t.Errorf("misafire %d", w.Code)
	}
	if days, _ := e.st.Activity(); len(days[guestOwner]) != 0 {
		t.Error("misafir bir hesap gibi sayıldı")
	}
	if err := e.st.PruneActivity(e.clock.Add(activityKeep+48*time.Hour), activityKeep); err != nil {
		t.Fatal(err)
	}
	if days, _ := e.st.Activity(); len(days) != 0 {
		t.Errorf("süresi dolan günler duruyor: %v", days)
	}
}
