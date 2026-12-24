package lang

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Literal is one string of a script: "…", '…' or a template `…`.
type Literal struct {
	Start, End int    // where it stands in the source, quotes and all
	Text       string // what it says: decoded, or a template's source between its backticks
	Template   bool
	Line       int
	// Name says what the string is for, as far as its surroundings tell: the
	// property it is given to ("title"), or the function it is handed to
	// ("toast()").
	Name string
	// Code marks one that names something rather than saying it: a property's
	// name, a case, a module's address.
	Code bool
	// Parent is the index of the template this one stands inside, -1 when none.
	Parent int
}

// Key is how a literal is written in the dictionary: a template keeps its
// backticks, so that `${n} alarm` is told from a string that says so.
func (l Literal) Key() string {
	if l.Template {
		return "`" + l.Text + "`"
	}
	return l.Text
}

// frame is an open bracket and what is known about the place inside it.
type frame struct {
	open byte
	call string // the function a "(" calls
	prop string // the property being given a value in a "{"
}

// Markup reports whether a template is a piece of a page with nothing filled in:
// its texts are looked up one by one, like a page's.
func (l Literal) Markup() bool {
	return l.Template && strings.Contains(l.Text, "</") && !strings.Contains(l.Text, "${")
}

// Literals reads the strings out of a script. It knows just enough of the
// language for that: comments, regular expressions, templates inside templates,
// and which bracket a string stands in.
func Literals(src []byte) []Literal {
	s := scanner{src: src, line: 1}
	s.code(-1)
	return s.out
}

type scanner struct {
	src    []byte
	i      int
	line   int
	out    []Literal
	frames []frame
	prev   string // the last token that was not a space or a comment
	before string // the one before it
}

func (s *scanner) push(tok string) { s.before, s.prev = s.prev, tok }

// code reads until the end, or until the "}" that closes a template's ${ }.
func (s *scanner) code(parent int) {
	depth := len(s.frames)
	for s.i < len(s.src) {
		c := s.src[s.i]
		switch {
		case c == '\n':
			s.line++
			s.i++
		case c == ' ' || c == '\t' || c == '\r':
			s.i++
		case c == '/' && s.at(1) == '/':
			for s.i < len(s.src) && s.src[s.i] != '\n' {
				s.i++
			}
		case c == '/' && s.at(1) == '*':
			end := bytes.Index(s.src[s.i+2:], []byte("*/"))
			if end < 0 {
				s.i = len(s.src)
				return
			}
			s.line += bytes.Count(s.src[s.i:s.i+2+end], []byte("\n"))
			s.i += end + 4
		case c == '/' && s.regexpHere():
			s.regexp()
			s.push("/re/")
		case c == '"' || c == '\'':
			s.quoted(c, parent)
		case c == '`':
			s.template(parent)
		case isWord(c):
			start := s.i
			for s.i < len(s.src) && isWord(s.src[s.i]) {
				s.i++
			}
			s.word(string(s.src[start:s.i]))
		case c == '}' && len(s.frames) == depth && parent >= 0:
			return // the template goes on
		default:
			s.punct(c)
			s.i++
		}
	}
}

func (s *scanner) at(n int) byte {
	if s.i+n < len(s.src) {
		return s.src[s.i+n]
	}
	return 0
}

// next is the first character after the spaces and comments that follow.
func (s *scanner) next() byte {
	for j := s.i; j < len(s.src); j++ {
		switch c := s.src[j]; {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
		case c == '/' && j+1 < len(s.src) && s.src[j+1] == '/':
			for j < len(s.src) && s.src[j] != '\n' {
				j++
			}
		default:
			return c
		}
	}
	return 0
}

func (s *scanner) top() *frame {
	if len(s.frames) == 0 {
		return nil
	}
	return &s.frames[len(s.frames)-1]
}

func (s *scanner) word(w string) {
	if f := s.top(); f != nil && f.open == '{' && (s.prev == "{" || s.prev == ",") && s.next() == ':' {
		f.prop = w
	}
	s.push(w)
}

func (s *scanner) punct(c byte) {
	switch c {
	case '(', '[', '{':
		f := frame{open: c}
		if c == '(' && len(s.prev) > 0 && isWord(s.prev[0]) {
			f.call = s.prev
		}
		s.frames = append(s.frames, f)
	case ')', ']', '}':
		if len(s.frames) > 0 {
			s.frames = s.frames[:len(s.frames)-1]
		}
	case ',':
		if f := s.top(); f != nil && f.open == '{' {
			f.prop = ""
		}
	}
	s.push(string(c))
}

// name is what the place a literal stands in is for.
func (s *scanner) name() string {
	for i := len(s.frames) - 1; i >= 0; i-- {
		switch f := s.frames[i]; {
		case f.prop != "":
			return f.prop
		case f.call != "" && !control[f.call]:
			return f.call + "()"
		}
	}
	return ""
}

var control = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "return": true, "catch": true}

func (s *scanner) quoted(q byte, parent int) {
	start := s.i
	s.i++
	for s.i < len(s.src) && s.src[s.i] != q {
		if s.src[s.i] == '\\' {
			s.i++
		}
		s.i++
	}
	s.i++
	end := min(s.i, len(s.src))
	asKey := s.next() == ':' && (s.prev == "{" || s.prev == ",")
	code := asKey || s.prev == "case" || s.prev == "from" || s.prev == "import"
	if asKey {
		if f := s.top(); f != nil && f.open == '{' {
			f.prop = unquote(string(s.src[start+1 : end-1]))
		}
	}
	s.out = append(s.out, Literal{Start: start, End: end, Text: unquote(string(s.src[start+1 : end-1])),
		Line: s.line, Name: s.name(), Code: code, Parent: parent})
	s.push(`""`)
}

func (s *scanner) template(parent int) {
	start, line := s.i, s.line
	at := len(s.out)
	s.out = append(s.out, Literal{Start: start, Template: true, Line: line, Name: s.name(), Parent: parent})
	s.i++
	for s.i < len(s.src) && s.src[s.i] != '`' {
		switch {
		case s.src[s.i] == '\\':
			s.i += 2
		case s.src[s.i] == '\n':
			s.line++
			s.i++
		case s.src[s.i] == '$' && s.at(1) == '{':
			s.i += 2
			held, prev, before := s.frames, s.prev, s.before
			s.push("{")
			s.code(at)
			s.frames, s.prev, s.before = held, prev, before
			s.i++ // the }
		default:
			s.i++
		}
	}
	s.i = min(s.i+1, len(s.src))
	s.out[at].End = s.i
	s.out[at].Text = string(s.src[start+1 : max(start+1, s.i-1)])
	s.push("``")
}

// regexpHere tells a regular expression from a division by what comes before.
func (s *scanner) regexpHere() bool {
	switch s.prev {
	case "":
		return true
	case ")", "]", "}", `""`, "``", "/re/":
		return false
	case "return", "typeof", "case", "in", "of", "delete", "void", "throw", "new", "else", "do", "await", "yield":
		return true
	}
	return !isWord(s.prev[0])
}

func (s *scanner) regexp() {
	s.i++
	for class := false; s.i < len(s.src); s.i++ {
		switch s.src[s.i] {
		case '\\':
			s.i++
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				s.i++
				for s.i < len(s.src) && isWord(s.src[s.i]) {
					s.i++
				}
				return
			}
		}
	}
}

func isWord(c byte) bool {
	return c == '_' || c == '$' || c >= utf8.RuneSelf || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// unquote reads a string's escapes.
func unquote(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		hex := func(n int) {
			if v, err := strconv.ParseUint(s[i+1:min(i+1+n, len(s))], 16, 32); err == nil {
				b.WriteRune(rune(v))
			}
			i += n
		}
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'x':
			hex(2)
		case 'u':
			if i+1 < len(s) && s[i+1] == '{' {
				end := strings.IndexByte(s[i:], '}')
				if v, err := strconv.ParseUint(s[i+2:i+end], 16, 32); err == nil {
					b.WriteRune(rune(v))
				}
				i += end
				continue
			}
			hex(4)
		case '\n':
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// quote writes a string as a script would.
func quote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

// Script gives back src with every string that find knows replaced. A template
// is replaced whole, the strings inside it with it; when only those are known,
// they alone.
func Script(src []byte, find func(Literal) (string, bool)) []byte {
	lits := Literals(src)
	var out bytes.Buffer
	at := 0
	for i := 0; i < len(lits); i++ {
		l := lits[i]
		if l.Start < at {
			continue
		}
		said, ok := find(l)
		if !ok {
			continue
		}
		out.Write(src[at:l.Start])
		if l.Template {
			out.WriteString("`" + said + "`")
		} else {
			out.WriteString(quote(said))
		}
		at = l.End
	}
	out.Write(src[at:])
	return out.Bytes()
}
