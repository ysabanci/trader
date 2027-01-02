package lang

import (
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Text puts the server's finished sentences into another language. The server
// writes a sentence where it knows what happened — "en fazla 200 alarm
// kurulabilir" — and it is translated where it leaves, by the format it was
// written with: the dictionary holds "en fazla %d alarm kurulabilir", and what
// stood at the %d goes to the %d of the English.
type Text struct {
	whole map[string]string // sentences with nothing to fill in
	forms []form            // the others, the most particular first
	seen  sync.Map          // sentence → English, for the ones asked often
	said  sync.Map          // and back, for the ones that return (Unsay)
	held  atomic.Int64
}

type form struct {
	re     *regexp.Regexp
	pieces []string // the English around its fills
	fills  []int    // which capture each fill takes
	weight int
}

// A percent sign before a figure ("%3 günlük") or a word ("3% daily") is only that.
var verb = regexp.MustCompile(`%(\[(\d+)\])?[-+#0]*\d*(\.\d+)?[sdvqwgfx%]`)

func newText(said map[string]string) *Text {
	t := &Text{whole: map[string]string{}}
	for tr, en := range said {
		tr, en = strings.ReplaceAll(tr, `\n`, "\n"), strings.ReplaceAll(en, `\n`, "\n")
		if !verb.MatchString(tr) {
			t.whole[tr] = en
			continue
		}
		t.forms = append(t.forms, newForm(tr, en))
	}
	sort.Slice(t.forms, func(i, j int) bool { return t.forms[i].weight > t.forms[j].weight })
	return t
}

func newForm(tr, en string) form {
	var f form
	var re strings.Builder
	re.WriteString(`(?s)^`)
	at, n := 0, 0
	for _, m := range verb.FindAllStringIndex(tr, -1) {
		re.WriteString(regexp.QuoteMeta(tr[at:m[0]]))
		f.weight += m[0] - at
		switch v := tr[m[0]:m[1]]; {
		case v == "%%":
			re.WriteString("%")
		case strings.HasSuffix(v, "d"):
			re.WriteString(`([-+−]?[\d.,]+)`)
			n++
		case m[1] == len(tr): // a remark at the end, which there may be none of
			re.WriteString(`(.*?)`)
			n++
		default:
			re.WriteString(`(.+?)`)
			n++
		}
		at = m[1]
	}
	re.WriteString(regexp.QuoteMeta(tr[at:]) + `$`)
	f.weight += len(tr) - at
	f.re = regexp.MustCompile(re.String())
	at, n = 0, 0
	var text strings.Builder
	for _, m := range verb.FindAllStringSubmatchIndex(en, -1) {
		text.WriteString(en[at:m[0]])
		at = m[1]
		if en[m[0]:m[1]] == "%%" {
			text.WriteByte('%')
			continue
		}
		which := n
		if m[4] >= 0 {
			which = int(en[m[4]]-'0') - 1
		}
		n++
		f.pieces, f.fills = append(f.pieces, text.String()), append(f.fills, which+1)
		text.Reset()
	}
	text.WriteString(en[at:])
	f.pieces = append(f.pieces, text.String())
	return f
}

// Say is a sentence in this language; one it does not know comes back as it is.
// What a form is filled with is looked up in its turn, so a reason inside a
// sentence is translated with it. A message of several lines is taken line by
// line when it is not known whole, and a line by its parts, between the dots or
// after a colon.
func (d *Dict) Say(s string) string {
	if d == nil || s == "" {
		return s
	}
	en := d.text.say(s, 0)
	if en != s && len(en) > 24 {
		d.text.said.LoadOrStore(en, s)
	}
	return en
}

// Known is a sentence in this language if the dictionary has it as it stands,
// with nothing filled in: for texts that may as well be somebody's own.
func (d *Dict) Known(s string) string {
	if d == nil {
		return s
	}
	if en, ok := d.text.whole[s]; ok {
		return en
	}
	return d.Word(s)
}

// Unsay is the sentence that Say gave this for, if it did since the start.
func (d *Dict) Unsay(s string) string {
	if d == nil {
		return s
	}
	if tr, ok := d.text.said.Load(s); ok {
		return tr.(string)
	}
	return s
}

func (t *Text) say(s string, depth int) string {
	if en, ok := t.whole[s]; ok {
		return en
	}
	if en, ok := t.seen.Load(s); ok {
		return en.(string)
	}
	core := strings.TrimSpace(s)
	if core != s && core != "" {
		i := strings.Index(s, core)
		return s[:i] + t.say(core, depth) + s[i+len(core):]
	}
	if depth > 3 {
		return s
	}
	for _, f := range t.forms {
		m := f.re.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		var b strings.Builder
		for i, p := range f.pieces {
			b.WriteString(p)
			if i < len(f.fills) && f.fills[i] < len(m) {
				b.WriteString(t.say(m[f.fills[i]], depth+1))
			}
		}
		return t.keep(s, plural(b.String()))
	}
	for _, by := range []string{"\n", " · ", ": "} {
		if strings.Contains(s, by) {
			parts := strings.Split(s, by)
			for i, p := range parts {
				parts[i] = t.say(p, depth)
			}
			return t.keep(s, strings.Join(parts, by))
		}
	}
	return t.keep(s, s)
}

// keep remembers a few thousand answers: the same alert text goes to many.
func (t *Text) keep(s, en string) string {
	if t.held.Add(1) < 4000 {
		t.seen.Store(s, en)
	}
	return en
}

// plural settles "2 alert(s)" and "1 alert(s)" once the number is known.
var counted = regexp.MustCompile(`([\d.,]+)( [^()\d]*?)\((s|es)\)`)

func plural(s string) string {
	if !strings.Contains(s, "(") {
		return s
	}
	return counted.ReplaceAllStringFunc(s, func(m string) string {
		p := counted.FindStringSubmatch(m)
		if p[1] == "1" {
			return p[1] + p[2]
		}
		return p[1] + p[2] + p[3]
	})
}
