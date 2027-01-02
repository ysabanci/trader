package lang

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Nothing the panel says may lack an English: a string added in Turkish alone
// would turn up in the middle of an English page. What is missing is listed;
// its entry goes to the file in en/ its subject belongs to, one line when the
// word stays as it is.

var (
	letters = regexp.MustCompile(`[çğıöşüÇĞİÖŞÜ]|\bK/Z\b`) // and the one abbreviation without a word in it
	words   = regexp.MustCompile(`\p{L}{2,}`)
	markup  = regexp.MustCompile(`\$\{[^}]*\}|<[^>]*>|https?://\S+`)
)

// vocabulary is the words of the dictionary: tr has those on its Turkish side
// alone, which tell "3 bekleyen" or "Ekim" with no letter to give them away.
type vocabulary struct{ tr, en map[string]bool }

func wordsOf(d *Dict) vocabulary {
	v := vocabulary{map[string]bool{}, map[string]bool{}}
	collect := func(to map[string]bool, s string) {
		for _, w := range words.FindAllString(markup.ReplaceAllString(s, " "), -1) {
			to[strings.ToLower(w)] = true
		}
	}
	add := func(all map[string]string) {
		for tr, en := range all {
			collect(v.en, en)
			if tr != en {
				collect(v.tr, tr)
			}
		}
	}
	add(d.all)
	for _, in := range d.in {
		add(in)
	}
	for w := range v.en {
		delete(v.tr, w)
	}
	return v
}

// ending is how a Turkish word the dictionary has never seen may still be told:
// "haftada", "takipte", "bekliyor".
var ending = regexp.MustCompile(`^[a-z]{2,}(?:lar|ler|dan|den|tan|ten|yor|mek|mak|[aeioulnrzmyg]d[ae]|[pkfsh]t[ae])$`)

// quiet are the places in a script where a Turkish word is not said: a class,
// an address of the page, the key a record is found by.
var quiet = map[string]bool{
	"class": true, "$()": true, "$$()": true, "id": true, "goTo()": true, "el()": true, "add()": true, "toggle()": true,
	"closest()": true, "k": true, "c": true, "group": true, "val()": true,
}

// untold are the strings nobody reads though they look Turkish: a key, the text
// of a panic. "* word" is untold wherever it is, "file.js word" in one file, and
// "file.go *" says that nothing in the file is for a reader.
var untold = func() map[string]bool {
	b, _ := os.ReadFile("testdata/untold.txt")
	m := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "# ") {
			m[l] = true
		}
	}
	return m
}()

func isUntold(file, s string) bool {
	s = strings.TrimSpace(s)
	return untold[file+" "+s] || untold["* "+s] || untold[file+" *"]
}

func TestEveryStringOfThePagesHasAnEnglish(t *testing.T) {
	d := Load(English)
	vocab := wordsOf(d)
	turkish := func(s string) bool {
		if letters.MatchString(s) {
			return true
		}
		for _, w := range words.FindAllString(s, -1) {
			if w = strings.ToLower(w); vocab.tr[w] || (ending.MatchString(w) && !vocab.en[w]) {
				return true
			}
		}
		return false
	}
	pages, _ := filepath.Glob("../../web/*.html")
	for _, f := range pages {
		b, _ := os.ReadFile(f)
		for _, m := range d.MissingIn(filepath.Base(f), b) {
			if turkish(m) {
				t.Errorf("%s: %q", filepath.Base(f), m)
			}
		}
	}
	styles, _ := filepath.Glob("../../web/*.css")
	for _, f := range styles {
		b, _ := os.ReadFile(f)
		for _, m := range StyleTexts(b) {
			if _, ok := d.find(filepath.Base(f), m); !ok && turkish(m) {
				t.Errorf("%s: %q", filepath.Base(f), m)
			}
		}
	}
	scripts, _ := filepath.Glob("../../web/*.js")
	if len(scripts) < 40 || len(pages) < 5 {
		t.Fatalf("web/ okunamadı: %d betik, %d sayfa", len(scripts), len(pages))
	}
	for _, f := range scripts {
		b, _ := os.ReadFile(f)
		name := filepath.Base(f)
		ls := Literals(b)
		known := make([]bool, len(ls))
		for i, l := range ls {
			miss := d.Missing(name, l)
			known[i] = len(miss) == 0
			for p := l.Parent; p >= 0 && !known[i]; p = ls[p].Parent {
				known[i] = known[p]
			}
			if known[i] || l.Code {
				continue
			}
			for _, m := range miss {
				// Without a Turkish letter a word may be a key or an address: those
				// are told by where they stand, or are in untold.txt.
				said := outside(m)
				if letters.MatchString(said) || (turkish(said) && !quiet[l.Name] && !isUntold(name, m)) {
					t.Errorf("%s:%d (%s): %q", name, l.Line, l.Name, m)
				}
			}
		}
	}
}

// outside is a template without what is written inside its ${…}: the strings
// there are literals of their own.
func outside(s string) string {
	var b strings.Builder
	depth := 0
	for i := 0; i < len(s); i++ {
		switch {
		case depth == 0 && strings.HasPrefix(s[i:], "${"):
			depth, i = 1, i+1
			b.WriteByte(' ')
		case depth > 0 && s[i] == '{':
			depth++
		case depth > 0 && s[i] == '}':
			depth--
		case depth == 0:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func serverEntries() map[string]string {
	b, _ := files.ReadFile("en/server.txt")
	have := map[string]string{}
	parse(string(b), have, map[string]map[string]string{})
	return have
}

// What the server says is looked up by its format, or by the whole sentence the
// format is a piece of: either way the words of the string are on the Turkish
// side of server.txt.
func TestEverySentenceOfTheServerHasAnEnglish(t *testing.T) {
	var all strings.Builder
	for tr := range serverEntries() {
		all.WriteString(strings.ReplaceAll(tr, `\n`, "\n") + "\x00")
	}
	for tr := range Load(English).words {
		all.WriteString(tr + "\x00")
	}
	said, n := all.String(), 0
	filepath.WalkDir("../..", func(p string, e os.DirEntry, err error) error {
		if err != nil || filepath.Ext(p) != ".go" || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		name := strings.TrimPrefix(strings.TrimPrefix(filepath.ToSlash(p), "../../"), "internal/")
		if strings.HasPrefix(name, "lang/") || strings.HasPrefix(name, ".") || (strings.HasPrefix(name, "cmd/") && !strings.HasPrefix(name, "cmd/trader/")) {
			return nil
		}
		src, _ := os.ReadFile(p)
		list, err := GoStrings(name, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range list {
			// The program's own words are for its log and its terminal, but for what
			// it hands the System page.
			if !letters.MatchString(x.Text) || (strings.HasPrefix(name, "cmd/") && !strings.HasPrefix(x.Call, "board.")) {
				continue
			}
			n++
			for _, line := range strings.Split(x.Text, "\n") {
				line = strings.Trim(line, " ·") // the parts of a line are looked up on their own
				if letters.MatchString(line) && !strings.Contains(said, line) && !isUntold(name, line) {
					t.Errorf("%s:%d: %q", name, x.Line, line)
				}
			}
		}
		return nil
	})
	if n < 500 {
		t.Fatalf("sunucunun metinleri okunamadı: %d", n)
	}
}

// An entry's two sides are filled in with the same things, and the English one
// has no Turkish left in it.
func TestEntriesAreWhole(t *testing.T) {
	fills := func(s string) int { return len(verb.FindAllString(strings.ReplaceAll(s, "%%", ""), -1)) }
	for tr, en := range serverEntries() {
		if fills(tr) != fills(en) {
			t.Errorf("%q → %q", tr, en)
		}
		if letters.MatchString(en) {
			t.Errorf("İngilizcesinde Türkçe harf: %q", en)
		}
	}
	d := Load(English)
	check := func(all map[string]string) {
		for tr, en := range all {
			if tr != en && letters.MatchString(en) && !isUntold("*", en) {
				t.Errorf("İngilizcesinde Türkçe harf: %q", en)
			}
			if strings.HasPrefix(tr, "`") != strings.HasPrefix(en, "`") {
				t.Errorf("şablon tek yanda: %q → %q", tr, en)
			}
		}
	}
	check(d.all)
	for _, in := range d.in {
		check(in)
	}
}

// A short word may be a name in the code and not a word on the page: "tr" is a
// row of a table, "bar" an event of the stream. An entry for one of those holds
// only where it is said (places.txt).
func TestNamesInTheCodeAreLeftAlone(t *testing.T) {
	d := Load(English)
	name := regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	taken := map[string]bool{"el()": true, "onLive()": true, "$()": true, "$$()": true, "closest()": true, "matches()": true, "addEventListener()": true,
		"setAttribute()": true, "getAttribute()": true, "get()": true, "set()": true, "has()": true, "getItem()": true, "setItem()": true, "removeItem()": true,
		"includes()": true, "startsWith()": true, "setPane()": true, "toggle()": true, "add()": true, "remove()": true, "contains()": true, "class": true,
		"id": true, "type": true, "key": true, "k": true, "api()": true, "post()": true, "send()": true}
	scripts, _ := filepath.Glob("../../web/*.js")
	for _, f := range scripts {
		b, _ := os.ReadFile(f)
		file := filepath.Base(f)
		for _, l := range Literals(b) {
			if l.Template || l.Code || !taken[l.Name] || !name.MatchString(l.Text) {
				continue
			}
			if en := d.Text(file+":"+l.Name, l.Text); en != l.Text {
				t.Errorf("%s:%d (%s): %q → %q", file, l.Line, l.Name, l.Text, en)
			}
		}
	}
}

// The notes of the payout rules and the leverages are data, not strings of the source.
func TestEveryNoteOfAFirmHasAnEnglish(t *testing.T) {
	have := serverEntries()
	for _, file := range []string{"payouts.txt", "leverage.txt"} {
		b, err := os.ReadFile("../prop/" + file)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, l := range strings.Split(string(b), "\n") {
			if note, ok := strings.CutPrefix(l, "> "); ok {
				if n++; have[note] == "" {
					t.Errorf("prop/%s: %q", file, note)
				}
			}
		}
		if n == 0 {
			t.Errorf("prop/%s: not okunamadı", file)
		}
	}
}

// An entry is written once: of two that differ, the order of the files' names
// would decide.
func TestEntriesAreWrittenOnce(t *testing.T) {
	where := map[string]string{}
	for _, f := range []string{"app", "chart", "guide", "pages", "trade", "words"} {
		b, err := files.ReadFile("en/" + f + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range strings.Split(string(b), "\n\n") {
			tr, _, _ := strings.Cut(strings.TrimSpace(entry), "\n")
			if tr == "" || strings.HasPrefix(tr, "# ") {
				continue
			}
			if was, ok := where[tr]; ok {
				t.Errorf("%q hem %s.txt hem %s.txt içinde", tr, was, f)
			}
			where[tr] = f
		}
	}
}
