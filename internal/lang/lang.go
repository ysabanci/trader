// Package lang gives the panel its second language.
//
// The panel is written in Turkish: its scripts, its pages and the server's own
// sentences say what they say where they say it, and nothing in them knows of
// another language. The English panel is made from them once, when the service
// starts: every string that has an English in en/*.txt is replaced, in the
// scripts, in the pages, and in what the server answers to someone reading in
// English. A visitor downloads one language, the Turkish panel is byte for byte
// what it was, and a sentence without an English fails a test
// (complete_test.go) instead of turning up on somebody's screen.
//
// The dictionary is two lines an entry, Turkish and then English, with an empty
// line between entries. An entry of one line is a word that stays as it is.
//
//	Alarm kur…
//	Set an alert…
//
//	`${n} alarm`
//	`${n} alert${n === 1 ? "" : "s"}`
//
//	Stop loss
//
// Backticks mark a script's template, whose ${…} is code in both languages; in
// server.txt a line is a format, %d and %s and all; words.txt has the words that
// are data (Word). Below "## chart.js" entries hold for that file alone, below
// "## chart.js:title" for what is given there as a title, up to the next "##";
// "## *" goes back to all. A line that starts with "# " is a remark.
package lang

import (
	"embed"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// The languages. Turkish is the source and the default.
const (
	Turkish = "tr"
	English = "en"
)

//go:embed en/*.txt
var files embed.FS

// Dict is what a language says for each Turkish string.
type Dict struct {
	code  string                       // the language's own
	all   map[string]string            // everywhere
	in    map[string]map[string]string // in one file, before the ones above
	text  *Text                        // the server's sentences
	words map[string]string            // what is data, and shown
	back  map[string]string            // and the way back
}

// Load reads the dictionary of a language, nil for the source's own.
func Load(code string) *Dict {
	if code != English {
		return nil
	}
	return dicts[code]
}

var dicts = map[string]*Dict{English: read(files, "en")}

func read(fsys fs.FS, dir string) *Dict {
	d := &Dict{code: path.Base(dir), all: map[string]string{}, in: map[string]map[string]string{}, words: map[string]string{}, back: map[string]string{}}
	names, _ := fs.Glob(fsys, path.Join(dir, "*.txt"))
	sort.Strings(names)
	server := map[string]string{}
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			continue
		}
		to := d.all
		switch path.Base(n) {
		case "server.txt":
			to = server
		case "words.txt":
			to = d.words
		}
		parse(string(b), to, d.in)
	}
	for tr, en := range d.words {
		d.back[en] = tr
		d.all[tr] = en
		server[tr] = en
	}
	d.text = newText(server)
	return d
}

// parse reads one file's entries into all, and those of a file's own section
// into in.
func parse(src string, all map[string]string, in map[string]map[string]string) {
	to := all
	var entry []string
	flush := func() {
		if len(entry) > 0 {
			to[entry[0]] = entry[len(entry)-1]
		}
		entry = entry[:0]
	}
	for _, line := range strings.Split(src, "\n") {
		switch line = strings.TrimSpace(line); {
		case line == "":
			flush()
		case strings.HasPrefix(line, "## "):
			flush()
			to = all
			if name := strings.TrimSpace(line[3:]); name != "*" {
				if in[name] == nil {
					in[name] = map[string]string{}
				}
				to = in[name]
			}
		case strings.HasPrefix(line, "# "):
		default:
			entry = append(entry, line)
		}
	}
	flush()
}

// entry is what the dictionary has for a key at a place: a file, or a file and
// what the string is given to there ("chart.js:title").
func (d *Dict) entry(place, key string) (string, bool) {
	if d == nil {
		return "", false
	}
	if en, ok := d.in[place][key]; ok {
		return en, true
	}
	if file, _, named := strings.Cut(place, ":"); named {
		if en, ok := d.in[file][key]; ok {
			return en, true
		}
	}
	en, ok := d.all[key]
	return en, ok
}

// find looks a string up without the spaces around it, which are kept.
func (d *Dict) find(place, said string) (string, bool) {
	core := strings.TrimSpace(said)
	en, ok := d.entry(place, strings.ReplaceAll(core, "\n", `\n`))
	if !ok || core == "" {
		return "", false
	}
	i := strings.Index(said, core)
	return said[:i] + strings.ReplaceAll(en, `\n`, "\n") + said[i+len(core):], true
}

// Text is a string of a file in this language, itself when it is not known.
func (d *Dict) Text(place, said string) string {
	if en, ok := d.find(place, said); ok {
		return en
	}
	return said
}

// template is find for a script's template: its source, the backticks not in
// it, and its escapes left as they are written.
func (d *Dict) template(place, src string) (string, bool) {
	core := strings.TrimSpace(src)
	en, ok := d.entry(place, "`"+strings.ReplaceAll(core, "\n", "⏎")+"`")
	if !ok || len(en) < 2 || en[0] != '`' {
		return "", false
	}
	i := strings.Index(src, core)
	return src[:i] + strings.ReplaceAll(en[1:len(en)-1], "⏎", "\n") + src[i+len(core):], true
}

// Missing is what of a literal the dictionary does not know, if only to leave
// it: the literal, or the texts of the markup it is.
func (d *Dict) Missing(file string, l Literal) []string {
	place := file + ":" + l.Name
	if l.Template {
		if _, ok := d.template(place, l.Text); ok {
			return nil
		}
		if l.Markup() {
			return d.MissingIn(file, []byte(l.Text))
		}
		return []string{l.Text}
	}
	if _, ok := d.find(place, l.Text); ok {
		return nil
	}
	return []string{l.Text}
}

// MissingIn is the texts of a page the dictionary does not know.
func (d *Dict) MissingIn(file string, page []byte) []string {
	var out []string
	for _, p := range Pieces(page) {
		if _, ok := d.find(file, p.Text); !ok {
			out = append(out, p.Text)
		}
	}
	return out
}

// Style is a style sheet in this language: the few words it writes itself.
func (d *Dict) Style(file string, src []byte) []byte {
	if d == nil {
		return src
	}
	return styleText.ReplaceAllFunc(src, func(m []byte) []byte {
		sm := styleText.FindSubmatch(m)
		if en, ok := d.find(file, string(sm[2])); ok {
			return []byte(string(sm[1]) + en + `"`)
		}
		return m
	})
}

var styleText = regexp.MustCompile(`(content:\s*")([^"\\]+)"`)

// StyleTexts lists them.
func StyleTexts(src []byte) []string {
	var out []string
	for _, m := range styleText.FindAllSubmatch(src, -1) {
		out = append(out, string(m[2]))
	}
	return out
}

// Script is a script in this language.
func (d *Dict) Script(file string, src []byte) []byte {
	if d == nil {
		return src
	}
	return Script(src, func(l Literal) (string, bool) {
		place := file + ":" + l.Name
		switch {
		case l.Code: // a key, a case: only a word that is data is said there
			w, ok := d.words[l.Text]
			return w, ok
		case l.Template:
			if en, ok := d.template(place, l.Text); ok || !l.Markup() {
				return en, ok
			}
			return string(d.Page(file, []byte(l.Text))), true
		}
		return d.find(place, l.Text)
	})
}

// Word is a word that is data — a session's name, "Evet", an evaluation's phase —
// in this language, or a name that ends in one ("Maven 2K · Faz 1 #2"). Such a
// word is kept in Turkish whatever its owner reads in, so that what is counted
// and compared stays one thing; Unword is the way back.
func (d *Dict) Word(s string) string {
	if d == nil {
		return s
	}
	return swap(d.words, s)
}

// Unword is what a word written in this language is kept as.
func (d *Dict) Unword(s string) string {
	if d == nil {
		return s
	}
	return swap(d.back, s)
}

func swap(words map[string]string, s string) string {
	if w, ok := words[s]; ok {
		return w
	}
	i := strings.LastIndex(s, " · ")
	if i < 0 {
		return s
	}
	i += len(" · ")
	last, number, _ := strings.Cut(s[i:], " #")
	w, ok := words[last]
	if !ok {
		return s
	}
	if number != "" {
		w += " #" + number
	}
	return s[:i] + w
}
