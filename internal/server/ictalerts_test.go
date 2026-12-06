package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"trader/internal/market"
	"trader/internal/notify"
	"trader/internal/store"
)

// TestICTChoicesAreKeptPerAccount: an account saves which ICT events it
// wants; the choice is cleaned up, refused when it names something unknown,
// and only an account whose messages reach a phone is read for. An
// administrator who never chose keeps the old BTC 1h/4h reading.
func TestICTChoicesAreKeptPerAccount(t *testing.T) {
	e := newAuthEnv(t)
	e.srv.SetTelegram(notify.New("tok", "1", "", "http://127.0.0.1:0"))
	_, cookie := e.login(reqOpts{})
	get := func() map[string]any {
		var got map[string]any
		json.Unmarshal(e.do("GET", "/api/alerts/ict", reqOpts{cookie: cookie}).Body.Bytes(), &got)
		return got
	}
	if g := get(); g["chosen"] != false || g["telegram"] != false || len(g["prefs"].(map[string]any)["symbols"].([]any)) != 0 {
		t.Fatalf("başlangıç: %v", g)
	}

	put := func(body string) (int, string) {
		w := e.do("PUT", "/api/alerts/ict", reqOpts{cookie: cookie, site: "same-origin", body: body})
		return w.Code, w.Body.String()
	}
	code, body := put(`{"symbols":["binance:BTCUSDT","binance:BTCUSDT"," "],"frames":["4h","1h"],"kinds":["crt","mss"],"zones":["Londra"]}`)
	if code != http.StatusOK || !strings.Contains(body, `"symbols":["binance:BTCUSDT"]`) ||
		!strings.Contains(body, `"frames":["1h","4h"]`) || !strings.Contains(body, `"kinds":["mss","crt"]`) {
		t.Fatalf("kayıt: %d %s", code, body)
	}
	for _, bad := range []string{
		`{"symbols":["binance:BTCUSDT"],"frames":["2h"]}`,
		`{"symbols":["binance:BTCUSDT"],"frames":["1h"],"kinds":["fvg"]}`,
		`{"symbols":["binance:BTCUSDT"],"frames":["1h"],"zones":["Tokyo"]}`,
	} {
		if code, body := put(bad); code != http.StatusBadRequest {
			t.Fatalf("kabul edilmemeliydi: %s → %d %s", bad, code, body)
		}
	}
	var many []string
	for i := 0; i < 11; i++ {
		many = append(many, fmt.Sprintf(`"binance:C%dUSDT"`, i))
	}
	if code, _ := put(`{"symbols":[` + strings.Join(many, ",") + `],"frames":["1h"]}`); code != http.StatusBadRequest {
		t.Fatalf("11 sembol kabul edildi: %d", code)
	}

	// Not linked: nothing is read for it. Linked: its choice is.
	u, _ := e.st.UserByEmail(testEmail)
	if subs := e.srv.ICTSubs(); len(subs) != 0 {
		t.Fatalf("Telegram'sız hesap okundu: %+v", subs)
	}
	if err := e.st.LinkTelegram(u.Owner(), "55", "@a", e.clock); err != nil {
		t.Fatal(err)
	}
	subs := e.srv.ICTSubs()
	if len(subs) != 1 || subs[0].Owner != u.Owner() || !slices.Equal(subs[0].Frames, []market.Interval{market.Hour1, market.Hour4}) ||
		!slices.Equal(subs[0].Zones, []string{"Londra"}) {
		t.Fatalf("abonelik: %+v", subs)
	}

	// An administrator who never chose: the old reading.
	adm, err := e.st.CreateUser("yonetici@example.com", "x", e.clock)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetRole(adm.ID, store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	subs = e.srv.ICTSubs()
	var admSub bool
	for _, s := range subs {
		if s.Owner == adm.Owner() {
			admSub = slices.Equal(s.Symbols, []string{"binance:BTCUSDT"}) && slices.Equal(s.Frames, []market.Interval{market.Hour1, market.Hour4}) && len(s.Kinds) == 0
		}
	}
	if !admSub {
		t.Fatalf("yöneticinin varsayılanı yok: %+v", subs)
	}
}
