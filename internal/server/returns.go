package server

import (
	"log"
	"net/http"
	"time"

	"trader/internal/store"
)

// The administrator's Kullanıcılar page: who uses the panel, and above all
// who came back. A sign-up says little; someone still opening the page in
// their second week found something in it.

// userZone is the day the accounts live by: Turkey's, which keeps no
// daylight saving. A day in UTC would file a late evening under tomorrow.
var userZone = time.FixedZone("UTC+3", 3*3600)

const (
	// activityKeep is how long the days are kept, as the sign-in log is.
	activityKeep = 180 * 24 * time.Hour
	// activityShown is how many days the page draws.
	activityShown = 28
)

func userDay(t time.Time) string { return t.In(userZone).Format(store.DayFormat) }

// noteActivity records that owner is here today, once a day.
func (s *Server) noteActivity(owner string, now time.Time) {
	day := userDay(now)
	s.seedMu.Lock()
	if s.activeOn == nil {
		s.activeOn = map[string]string{}
	}
	known := s.activeOn[owner] == day
	s.activeOn[owner] = day
	s.seedMu.Unlock()
	if known {
		return
	}
	if err := s.store.LogActivity(owner, day); err != nil {
		log.Printf("kullanım günü yazılamadı: %v", err)
	}
}

// The second week's answer.
const (
	weekYes  = "yes"
	weekNo   = "no"
	weekWait = "wait" // not over yet
)

// secondWeek says whether one of days falls in the second week after
// created: the seventh to the thirteenth day after it.
func secondWeek(created, now time.Time, days []string) string {
	first := created.In(userZone)
	from, to := first.AddDate(0, 0, 7).Format(store.DayFormat), first.AddDate(0, 0, 13).Format(store.DayFormat)
	for _, d := range days {
		if d >= from && d <= to {
			return weekYes
		}
	}
	if userDay(now) <= to {
		return weekWait
	}
	return weekNo
}

type accountReturn struct {
	Name    string    `json:"name"`
	Email   string    `json:"email"`
	Admin   bool      `json:"admin"`
	Created time.Time `json:"created"`
	Last    string    `json:"last"` // the last day here, empty for never
	Week2   string    `json:"week2"`
	Days    []bool    `json:"days"` // the last activityShown days, oldest first
	store.AccountUse
}

func (s *Server) adminReturns(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	if requireAdmin(w, r) == nil {
		return
	}
	view, err := s.returns(s.sessions.now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) returns(now time.Time) (map[string]any, error) {
	users, err := s.store.Users()
	if err != nil {
		return nil, err
	}
	days, err := s.store.Activity()
	if err != nil {
		return nil, err
	}
	use, err := s.store.AccountsUse()
	if err != nil {
		return nil, err
	}
	shown := make([]string, activityShown)
	for i := range shown {
		shown[i] = userDay(now.AddDate(0, 0, i-activityShown+1))
	}
	accounts := []accountReturn{}
	for _, u := range users {
		mine := days[u.Owner()]
		a := accountReturn{Name: u.Username, Email: u.Email, Admin: u.IsAdmin(), Created: u.Created,
			Week2: secondWeek(u.Created, now, mine), Days: make([]bool, activityShown), AccountUse: use[u.Owner()]}
		if len(mine) > 0 {
			a.Last = mine[len(mine)-1]
		}
		here := map[string]bool{}
		for _, d := range mine {
			here[d] = true
		}
		for i, d := range shown {
			a.Days[i] = here[d]
		}
		accounts = append(accounts, a)
	}
	week, err := s.store.GuestVisits(userDay(now.AddDate(0, 0, -6)))
	if err != nil {
		return nil, err
	}
	month, err := s.store.GuestVisits(shown[0])
	if err != nil {
		return nil, err
	}
	return map[string]any{"today": userDay(now), "accounts": accounts,
		"guests": map[string]int{"week": week, "month": month}}, nil
}
