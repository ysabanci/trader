package server

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"trader/internal/feed"
	"trader/internal/lang"
	"trader/internal/live"
	"trader/internal/market"
	"trader/internal/store"
	"trader/internal/xlsx"
)

// TestEnglishPanelIsWhole: the second set of files has every file of the first,
// none of them broken by what was put into it, and the same modules hanging
// together by the same names.
func TestEnglishPanelIsWhole(t *testing.T) {
	var logged bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(prev) })
	tr, en := buildAssets(os.DirFS("../../web"), true, nil), buildAssets(os.DirFS("../../web"), true, lang.Load(lang.English))
	if strings.Contains(logged.String(), "küçültülemedi") {
		t.Fatalf("çevrilince bozulan dosya: %s", logged.String())
	}
	if a, b := strings.Join(tr.moduleGraph("app.js"), ","), strings.Join(en.moduleGraph("app.js"), ","); a != b || a == "" {
		t.Fatalf("zincir değişti:\n%s\n%s", a, b)
	}
	names := regexp.MustCompile(`export\s*\{[^}]*\}|export (?:async )?(?:const|let|function\*?|class) (\w+)`)
	for n, b := range tr.files {
		if en.files[n] == nil {
			t.Errorf("%s İngilizcede yok", n)
			continue
		}
		if !strings.HasSuffix(n, ".js") || strings.Contains(n, "/") {
			continue
		}
		if a, b := len(names.FindAll(b, -1)), len(names.FindAll(en.files[n], -1)); a != b {
			t.Errorf("%s: %d dışa aktarım, İngilizcede %d", n, a, b)
		}
	}
	if !bytes.Contains(en.files["index.html"], []byte(`<html lang="en"`)) || !bytes.Contains(tr.files["index.html"], []byte(`<html lang="tr"`)) {
		t.Error("sayfanın dili yazmıyor")
	}
	if tr.files["front.en.webp"] != nil || bytes.Equal(tr.files["front.webp"], en.files["front.webp"]) {
		t.Error("giriş sayfasının resmi İngilizcede kendi resmi değil")
	}
	if tr.ver["app.js"] == en.ver["app.js"] {
		t.Error("iki dilin betiği aynı sürümü taşıyor")
	}
}

// languageServer is a single-user server over two small pages.
func languageServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	web := fstest.MapFS{
		"index.html": {Data: []byte(`<!doctype html><html lang="tr"><head><script type="module" src="/app.js"></script></head><body title="Kapat">Pano</body></html>`)},
		"app.js":     {Data: []byte(`import "./b.js"; document.title = "Pano";`)},
		"b.js":       {Data: []byte(`export const x = "Alarmlar";`)},
	}
	srv := New(feed.New(market.NewRegistryWith(&stubProvider{name: "binance"}, &catchAll{stubProvider{name: "yahoo", ivs: []market.Interval{market.Day1}}}), st), st, web, "127.0.0.1:8711")
	srv.SetSoleOwner("local")
	return srv, srv.Handler()
}

// ask sends a request with headers, name and value in turn.
func ask(h http.Handler, method, target, body string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = "127.0.0.1:8711"
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// TestLanguageIsChosen: the choice in the address, then the one kept, then what
// the browser and the country suggest; and Turkish for who says nothing.
func TestLanguageIsChosen(t *testing.T) {
	_, h := languageServer(t)
	for _, c := range []struct {
		target, want string
		headers      []string
	}{
		{"/", "tr", nil},
		{"/", "tr", []string{"Accept-Language", "tr-TR,tr;q=0.9,en;q=0.8"}},
		{"/", "tr", []string{"Accept-Language", "en-US,en;q=0.9,tr;q=0.4"}},
		{"/", "tr", []string{"Accept-Language", "en-US,en", "CF-IPCountry", "TR"}},
		{"/", "en", []string{"Accept-Language", "en-US,en;q=0.9"}},
		{"/", "en", []string{"Accept-Language", "de-DE,de", "CF-IPCountry", "DE"}},
		{"/", "en", []string{"Cookie", "lang=en"}},
		{"/", "tr", []string{"Cookie", "lang=tr", "Accept-Language", "en-US"}},
		{"/?lang=en", "en", []string{"Cookie", "lang=tr"}},
		{"/?lang=tr", "tr", []string{"Accept-Language", "en-US"}},
		{"/?lang=de", "tr", nil},
	} {
		w := ask(h, "GET", c.target, "", c.headers...)
		if !strings.Contains(w.Body.String(), `lang="`+c.want+`"`) {
			t.Errorf("%s %v: %s, beklenen %s", c.target, c.headers, w.Body.String()[:60], c.want)
		}
		kept := strings.Contains(w.Header().Get("Set-Cookie"), "lang="+c.want)
		if asked := strings.Contains(c.target, "lang=") && !strings.Contains(c.target, "lang=de"); kept != asked {
			t.Errorf("%s: seçim tutulması %v, beklenen %v", c.target, kept, asked)
		}
	}
}

// TestPagesAndTheirScriptsKeepTogether: a page's versioned files are its own
// language's, whatever has been chosen in another tab since.
func TestPagesAndTheirScriptsKeepTogether(t *testing.T) {
	_, h := languageServer(t)
	link := regexp.MustCompile(`/v/[0-9a-f]+/app\.js`)
	for _, c := range []struct{ code, other, word string }{{"tr", "en", "Pano"}, {"en", "tr", "Dashboard"}} {
		page := ask(h, "GET", "/", "", "Cookie", "lang="+c.code).Body.String()
		script := ask(h, "GET", link.FindString(page), "", "Cookie", "lang="+c.other)
		if !strings.Contains(script.Body.String(), c.word) || !strings.Contains(script.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s sayfasının betiği: %s (%s)", c.code, script.Body, script.Header().Get("Cache-Control"))
		}
	}
}

// TestAnswersAreInTheReadersLanguage: errors and the server's own words are put
// into English; what somebody wrote is not touched; words that are data go out
// in the reader's language and are kept in Turkish.
func TestAnswersAreInTheReadersLanguage(t *testing.T) {
	srv, h := languageServer(t)
	en := []string{"Cookie", "lang=en"}
	if got := ask(h, "POST", "/api/prop/profiles", `{"name":""}`, en...).Body.String(); !strings.Contains(got, "name") || strings.Contains(got, "olamaz") {
		t.Errorf("hata İngilizce değil: %s", got)
	}
	if got := ask(h, "POST", "/api/prop/profiles", `{"name":""}`).Body.String(); !strings.Contains(got, "profil adı boş olamaz") {
		t.Errorf("Türkçe hata: %s", got)
	}
	trade := `{"symbol":"EURUSD","side":"long","entryTime":"2026-10-15T06:30:00Z","entryPrice":1.085,"stopPrice":1.083,
		"rulesOk":"Yes","emotion":"Calm","bias":"Neutral","sessionTag":"Asia","account":"Funded","setup":"Other","note":"Yes, Asya ve Evet"}`
	if w := ask(h, "POST", "/api/journal", trade, en...); w.Code != http.StatusOK {
		t.Fatal(w.Body)
	}
	for code, want := range map[string]string{
		"tr": `"rulesOk":"Evet","emotion":"Sakin"`, "en": `"rulesOk":"Yes","emotion":"Calm"`,
	} {
		got := ask(h, "GET", "/api/journal", "", "Cookie", "lang="+code).Body.String()
		if !strings.Contains(got, want) || !strings.Contains(got, `"note":"Yes, Asya ve Evet"`) || !strings.Contains(got, `"account":"Funded"`) {
			t.Errorf("%s: %s", code, got)
		}
	}
	// A page left open in Turkish is answered in Turkish though another has turned.
	if got := ask(h, "GET", "/api/journal", "", "Cookie", "lang=en", "X-Lang", "tr").Body.String(); !strings.Contains(got, `"rulesOk":"Evet"`) {
		t.Errorf("Türkçe sayfaya: %s", got)
	}
	kept, err := srv.store.JournalTrades("local", store.JournalQuery{})
	if err != nil || len(kept) != 1 || kept[0].RulesOK != "Evet" || kept[0].SessionTag != "Asya" || kept[0].Setup != "Diğer" || kept[0].Bias != "Nötr" {
		t.Errorf("saklanan işlem: %+v %v", kept, err)
	}
	if got := ask(h, "GET", "/api/book/settings", "", en...).Body.String(); !strings.Contains(got, `"Overconfident"`) || strings.Contains(got, "Sakin") {
		t.Errorf("listeler: %s", got)
	}
	if got := ask(h, "GET", "/api/meta", "", en...).Body.String(); regexp.MustCompile(`[çğışİĞŞ]`).MatchString(got) {
		t.Errorf("strateji adları: %s", got)
	}
}

// TestLiveTextIsInTheReadersLanguage: of a stream, the sentences are translated
// and the prices pass as they are.
func TestLiveTextIsInTheReadersLanguage(t *testing.T) {
	frame, err := live.Event{Type: "alert", Data: map[string]any{"id": 7, "text": "🔔 trader bağlandı — seçtiğin bildirimler buraya gelecek.", "note": "kendi notum"}}.Frame()
	if err != nil {
		t.Fatal(err)
	}
	got := string(liveText("alert", frame))
	if strings.Contains(got, "bağlandı") || !strings.Contains(got, "kendi notum") || !strings.HasSuffix(got, "\n\n") || !strings.HasPrefix(got, "data: {") {
		t.Errorf("%q", got)
	}
	quote, _ := live.Event{Type: "quote", Data: live.Quote{Symbol: "binance:BTCUSDT", Price: 1}}.Frame()
	if &liveText("quote", quote)[0] != &quote[0] {
		t.Error("fiyat olayı kopyalandı")
	}
}

// TestJournalListsInEnglish: the lists a new account begins with are read in
// English and saved back as they are kept, and a setup's name is not mistaken for
// a firm's.
func TestJournalListsInEnglish(t *testing.T) {
	_, h := languageServer(t)
	type settings struct {
		Lists map[string][]string `json:"lists"`
	}
	read := func(l string) (string, settings) {
		var s settings
		w := ask(h, "GET", "/api/book/settings", "", "Cookie", "lang="+l)
		if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return w.Body.String(), s
	}
	body, en := read("en")
	if got := strings.Join(en.Lists["setup"], ","); got != "Breakout,Pullback,Trend continuation,Reversal,Ranging market,News,Other" {
		t.Errorf("setup: %s", got)
	}
	if got := strings.Join(en.Lists["session"], ","); got != "Asia,London,New York,Outside sessions" {
		t.Errorf("seans: %s", got)
	}
	if w := ask(h, "POST", "/api/book/settings", body, "Cookie", "lang=en"); w.Code != http.StatusOK {
		t.Fatal(w.Body)
	}
	if _, tr := read("tr"); strings.Join(tr.Lists["setup"], ",") != "Kırılım,Geri çekilme,Trend devamı,Dönüş,Yatay piyasa,Haber,Diğer" ||
		strings.Join(tr.Lists["session"], ",") != "Asya,Londra,New York,Seans dışı" {
		t.Errorf("saklanan: %v", tr.Lists)
	}
	for _, x := range [][3]string{{"setup", "Breakout", "Kırılım"}, {"account", "Breakout", "Breakout"}, {"name", "Breakout", "Breakout"}, {"account", "Funded", "Funded"}} {
		if got := keptAs(x[0], x[1]); got != x[2] {
			t.Errorf("%s %q: %q", x[0], x[1], got)
		}
	}
	for name, kept := range map[string]string{"Yükseliş": "Bullish", "Bullish": "Bullish", "DÜŞÜŞ": "Bearish", "Bearish": "Bearish", "Yatay": "Nötr", "Nötr": "Nötr",
		"Sideways": "Nötr", "neutral": "Nötr", "": "", "başka": "başka"} {
		if got := biasKept(name); got != kept {
			t.Errorf("yön %q: %q", name, got)
		}
	}
}

// TestWorkbookGoesBothWays: a workbook exported in one language is read back by
// a reader of the other, with nothing new in it.
func TestWorkbookGoesBothWays(t *testing.T) {
	_, h := languageServer(t)
	for _, body := range []string{
		`{"symbol":"XAUUSD","side":"short","entryTime":"2026-10-14T12:05:00Z","entryPrice":3718.5,"stopPrice":3723.5,"targetPrice":3708.5,"exitPrice":3708.5,"exitTime":"2026-10-14T12:05:00Z",
		  "outcome":"target","lots":0.02,"riskUsd":10,"pnl":19.4,"account":"Funded","sessionTag":"Seans dışı","setup":"Kırılım ve tekrar test","bias":"Nötr","rulesOk":"Evet","emotion":"Sakin","note":"iyi"}`,
		`{"book":"backtest","symbol":"EURUSD","side":"short","entryTime":"2026-09-16T09:00:00Z","manualR":-1,"mfeR":0.3,"ruleVersion":"v2","sample":"Kör test"}`,
	} {
		if w := ask(h, "POST", "/api/journal", body); w.Code != http.StatusOK {
			t.Fatal(w.Body)
		}
	}
	turkish := regexp.MustCompile(`[çğıöşüÇĞİÖŞÜ]`)
	for _, from := range []string{"tr", "en"} {
		file := ask(h, "GET", "/api/book/export", "", "Cookie", "lang="+from).Body.Bytes()
		book, err := xlsx.Read(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"Journal", "Backtest", map[string]string{"tr": "Ayarlar", "en": "Settings"}[from]} {
			sheet := book.Sheet(name)
			if sheet == nil {
				t.Fatalf("%s dosyasında %s yok", from, name)
			}
			for r := 1; r <= sheet.Rows() && from == "en"; r++ {
				for c := 1; c <= xlsx.MaxCols; c++ {
					if s := sheet.Cell(r, c).Text; turkish.MatchString(s) {
						t.Errorf("İngilizce %s %d:%d: %q", name, r, c, s)
					}
				}
			}
		}
		for _, to := range []string{"tr", "en"} {
			rep := decodeReport(t, ask(h, "POST", "/api/book/import", importBody(file, false, false), "Cookie", "lang="+to))
			if len(rep.Sheets) != 2 || rep.Sheets[0].New+rep.Sheets[1].New != 0 || rep.Sheets[0].Dup != 1 || rep.Sheets[1].Dup != 1 || rep.Settings == nil {
				t.Errorf("%s dosyası %s okununca: %+v %+v %q", from, to, rep.Sheets[0], rep.Sheets[1], rep.SettingsError)
			} else if e := strings.Join(rep.Settings.Lists["emotion"], ","); !strings.HasPrefix(e, map[string]string{"tr": "Sakin,Odaklı", "en": "Calm,Focused"}[to]) {
				t.Errorf("%s dosyasının listeleri %s okununca: %s", from, to, e)
			}
		}
	}
}

// TestAccountsAreWrittenToInTheirLanguage: what is sent with no page to ask goes
// by the account's own choice, Turkish until it makes one.
func TestAccountsAreWrittenToInTheirLanguage(t *testing.T) {
	srv, _ := languageServer(t)
	const said = "Bu sohbetin panelle bağlantısı kaldırıldı; buraya artık bildirim gelmeyecek."
	if got := srv.sayTo("local", said); got != said {
		t.Errorf("seçimsiz hesaba: %q", got)
	}
	srv.setAccountLang("local", lang.English)
	if got := srv.sayTo("local", said); got == said || strings.Contains(got, "sohbet") {
		t.Errorf("İngilizce okuyana: %q", got)
	}
	srv.langs.Clear() // a restart
	if got := srv.accountLang("local"); got != lang.English {
		t.Errorf("yeniden başlayınca: %q", got)
	}
	var kept string
	if err := srv.store.Pref("local", langPref, &kept); err != nil || kept != lang.English {
		t.Errorf("saklanan: %q %v", kept, err)
	}
}
