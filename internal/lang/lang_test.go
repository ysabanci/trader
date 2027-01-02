package lang

import (
	"strings"
	"testing"
)

func TestScriptReplacesOnlyWhatIsSaid(t *testing.T) {
	d := &Dict{all: map[string]string{}, in: map[string]map[string]string{}}
	parse("Kapat\nClose\n\n`${n} alarm`\n`${n} alert${n === 1 ? \"\" : \"s\"}`\n\naçık\nopen\n\nDevam\nIn progress\n\n## b.js\nKapat\nTurn off\n", d.all, d.in)
	for _, c := range []struct{ file, src, want string }{
		{"a.js", `x("Kapat"); // "Kapat"`, `x("Close"); // "Kapat"`},
		{"b.js", `x('Kapat')`, `x("Turn off")`},
		{"a.js", "t(`${n} alarm`)", "t(`${n} alert${n === 1 ? \"\" : \"s\"}`)"},
		{"a.js", "t(`${x ? \"açık\" : `<${y}>`} ·`)", "t(`${x ? \"open\" : `<${y}>`} ·`)"},
		{"a.js", `const o = { "Devam": "Devam", Kapat: " Kapat " };`, `const o = { "Devam": "In progress", Kapat: " Close " };`},
		{"a.js", `y = a ? "Kapat" : "Devam"`, `y = a ? "Close" : "In progress"`},
		{"a.js", `s.replace(/"Kapat"/g, ""); q = a / 2; r = "Kapat"`, `s.replace(/"Kapat"/g, ""); q = a / 2; r = "Close"`},
		{"a.js", `switch (v) { case "Devam": f() }`, `switch (v) { case "Devam": f() }`},
		{"a.js", `import { a } from "Kapat";`, `import { a } from "Kapat";`},
	} {
		if got := string(d.Script(c.file, []byte(c.src))); got != c.want {
			t.Errorf("%s\n  %s\n  beklenen %s", c.src, got, c.want)
		}
	}
}

func TestLiteralsKnowTheirPlace(t *testing.T) {
	src := "el(\"p\", { class: \"x\", title: a ? \"Bir\" : `İki ${b(\"Üç\")}` });\ntoast(\"Dört\");"
	got := map[string]string{}
	for _, l := range Literals([]byte(src)) {
		got[l.Text] = l.Name
	}
	for text, name := range map[string]string{"Bir": "title", "İki ${b(\"Üç\")}": "title", "Dört": "toast()", "x": "class"} {
		if got[text] != name {
			t.Errorf("%q: %q, beklenen %q", text, got[text], name)
		}
	}
}

func TestPageKeepsItsMarkup(t *testing.T) {
	d := &Dict{code: "en", all: map[string]string{"Giriş yap": "Sign in", "Şifre": "Password", "Grafikler": "Charts by", "ile çizilir.": "."}, in: map[string]map[string]string{}}
	src := `<html lang="tr"><!-- Şifre --><button title="Şifre" class="Şifre">
  Giriş yap
</button><p>Grafikler <a href="/x">TV</a> ile çizilir.</p><script>var a = "Şifre";</script>`
	want := `<html lang="en"><!-- Şifre --><button title="Password" class="Şifre">
  Sign in
</button><p>Charts by <a href="/x">TV</a> .</p><script>var a = "Şifre";</script>`
	if got := string(d.Page("x.html", []byte(src))); got != want {
		t.Errorf("%s", got)
	}
}

func TestSentencesAreFoundByTheirForm(t *testing.T) {
	d := &Dict{text: newText(map[string]string{
		"en fazla %d alarm kurulabilir; eskilerden silin": "you can have at most %d alert(s); delete old ones",
		"%s bulunamadı": "%s not found", "sembol": "the symbol", "Gerekçe: %s": "Reason: %s",
		"%s, %d. gün": "day %[2]d, %[1]s", "%%%d doldu": "%d%% used", "🔔 %s %s": "🔔 %s %s", "yukarı kesti": "crossed above",
	})}
	for tr, en := range map[string]string{
		"en fazla 200 alarm kurulabilir; eskilerden silin": "you can have at most 200 alerts; delete old ones",
		"en fazla 1 alarm kurulabilir; eskilerden silin":   "you can have at most 1 alert; delete old ones",
		"sembol bulunamadı":                                "the symbol not found", "Gerekçe: sembol bulunamadı": "Reason: the symbol not found",
		"Asya, 3. gün": "day 3, Asya", "%85 doldu": "85% used", "bilinmeyen cümle": "bilinmeyen cümle",
		"sembol\nBTC bulunamadı\nkendi notum": "the symbol\nBTC not found\nkendi notum",
	} {
		if got := d.Say(tr); got != en {
			t.Errorf("%q: %q, beklenen %q", tr, got, en)
		}
	}
}

func TestJSONKeepsEverythingElse(t *testing.T) {
	src := `{"name":"Asya","n":1.50,"list":["Asya",{"note":"Asya","deep":["x\"y"]}],"Asya":null}`
	got := string(JSON([]byte(src), func(name, v string, key bool) string {
		if v != "Asya" || key || name == "note" {
			return v
		}
		return "Asia"
	}))
	if want := `{"name":"Asia","n":1.50,"list":["Asia",{"note":"Asya","deep":["x\"y"]}],"Asya":null}`; got != want {
		t.Errorf("%s", got)
	}
	src = `{"books":{"A · Faz 1":{"net":1}},"Faz 1":"Faz 1"}`
	got = string(JSON([]byte(src), func(name, v string, key bool) string {
		if key && name != "books" {
			return v
		}
		return strings.Replace(v, "Faz", "Phase", 1)
	}))
	if want := `{"books":{"A · Phase 1":{"net":1}},"Faz 1":"Phase 1"}`; got != want {
		t.Errorf("%s", got)
	}
}

func TestEntriesAreReadAsWritten(t *testing.T) {
	d := &Dict{all: map[string]string{}, in: map[string]map[string]string{}}
	parse("# not\n\nBir\nOne\n\nStop loss\n\n## x.js\nBir\nFirst\n\n## *\nİki\\nsatır\nTwo\\nlines\n", d.all, d.in)
	for _, c := range [][3]string{{"a.js", "Bir", "One"}, {"x.js", "Bir", "First"}, {"a.js", " Stop loss ", " Stop loss "}, {"a.js", "İki\nsatır", "Two\nlines"}} {
		if got, ok := d.find(c[0], c[1]); !ok || got != c[2] {
			t.Errorf("%s %q: %q", c[0], c[1], got)
		}
	}
	if _, ok := d.find("a.js", "Üç"); ok || strings.Contains(strings.Join(nil, ""), "x") {
		t.Error("bilinmeyen bulundu")
	}
}

// Sentences as the server puts them together, looked up in the real dictionary.
func TestSentencesInTheRealDictionary(t *testing.T) {
	d := Load(English)
	for tr, en := range map[string]string{
		"Topstep Trading Combine 50K: toplam zarar yüzdesi 0 ile 100 arasında olmalı":                               "Topstep Trading Combine 50K: max loss percentage must be between 0 and 100",
		"31 firma henüz okunamadı · 13 firma elle izleniyor":                                                        "31 firms not read yet · 13 firms watched by hand",
		"31 firma aynı · 13 firma elle izleniyor":                                                                   "31 firms unchanged · 13 firms watched by hand",
		"son 24 saatte 3 · en son 12 dk önce":                                                                       "3 in the last 24 hours · latest: 12m ago",
		"veritabanı 600 MB (sınır 500 MB), disk %90 dolu (sınır %80)":                                               "database 600 MB (limit 500 MB), disk 90% full (limit 80%)",
		"📅 1 dk sonra haber · 15:30 (TR)":                                                                           "📅 News in 1 min · 15:30 (UTC+3)",
		"⛔ FTMO 2-Step 100K · Fonlanmış kapandı: günlük zarar limiti doldu · −5,000 $":                              "⛔ FTMO 2-Step 100K · Funded closed: daily loss limit reached · −5,000 $",
		"en çok 130.00 $ alınabilir":                                                                                "at most $130.00 can be taken",
		"teminat yetmiyor: 50 lot 1:10 kaldıraçla 375,025 $ ister, boşta 10,000 $ var; en çok 1.33 lot açılabilir":  "not enough margin: a size of 50 at 1:10 leverage needs $375,025, with $10,000 free; the most you can open is 1.33",
		"teminat yetmiyor: 2 lot 1:3.33 kaldıraçla 45,046 $ ister, hesapta 9,800 $ var; en çok 0.43 lot açılabilir": "not enough margin: a size of 2 at 1:3.33 leverage needs $45,046, with $9,800 in the account; the most you can open is 0.43",
		"⚠️ Demo BTC long 2 limit emri iptal: teminat yetmedi":                                                      "⚠️ Demo BTC long 2 limit order canceled: not enough margin",
		"📈 Demo BTC long 0.1 @ 75,010 (limit doldu)":                                                                "📈 Demo BTC long 0.1 @ 75,010 (limit filled)",
		"📈 Demo BTC long 0.1 @ 75,010 (limit doldu) · 14:05 mumunda":                                                "📈 Demo BTC long 0.1 @ 75,010 (limit filled) · 14:05 candle",
		"⏸ FTMO 2-Step 100K · Faz 1 bugünlük durdu: günlük zarar limiti doldu":                                      "⏸ FTMO 2-Step 100K · Phase 1 paused for today: daily loss limit reached",
		"Breakout hesabında kripto yok":                                                                             "Breakout accounts have no crypto",
		"Yazmadığı piyasa: enerji · endeks. Demoda geri çevrilmiyor.":                                               "Market it says nothing of: energy · indices. The demo doesn't refuse it.",
	} {
		if got := d.Say(tr); got != en {
			t.Errorf("%q: %q, beklenen %q", tr, got, en)
		}
	}
}

// A word that is data comes back as it was kept, whoever sends it.
func TestWordsLeadBack(t *testing.T) {
	d := Load(English)
	for tr, en := range d.words {
		if d.back[en] != tr {
			t.Errorf("%q ve %q aynı İngilizceye gidiyor: %q", tr, d.back[en], en)
		}
	}
	for tr, en := range map[string]string{
		"Maven Trading 3-Step 2K · Faz 1 #4": "Maven Trading 3-Step 2K · Phase 1 #4",
		"Breakout 5K · Fonlanmış":            "Breakout 5K · Funded", "Evet": "Yes", "Benim hesabım": "Benim hesabım", "a · b": "a · b",
	} {
		if got := d.Word(tr); got != en {
			t.Errorf("%q: %q, beklenen %q", tr, got, en)
		}
		if got := d.Unword(en); got != tr {
			t.Errorf("%q: %q, beklenen %q", en, got, tr)
		}
	}
}
