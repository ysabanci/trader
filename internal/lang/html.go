package lang

import (
	"bytes"
	"html"
	"regexp"
	"strings"
)

// said are the attributes a person reads, or a page shows for them elsewhere.
var saidAttr = regexp.MustCompile(`(\s(?:title|placeholder|aria-label|alt|label|content|data-tip|data-short|lang)=")([^"]*)(")`)

// Piece is one text of a page: between two tags, or in an attribute.
type Piece struct {
	Text string
	Attr string
	Line int
}

// Page is a page in this language. What stands between two tags is one entry;
// a sentence with a link in it is as many as the link cuts it into.
func (d *Dict) Page(file string, src []byte) []byte {
	if d == nil {
		return src
	}
	var out bytes.Buffer
	eachPiece(src, func(b []byte, attr string, _ int) {
		if attr == "lang" {
			out.WriteString(d.code)
			return
		}
		text := html.UnescapeString(string(b))
		if attr == "" {
			text = strings.Join(strings.Fields(text), " ")
		}
		en, ok := d.find(file, text)
		if !ok {
			out.Write(b)
			return
		}
		if attr == "" {
			out.WriteString(outer(b, true))
			out.WriteString(html.EscapeString(strings.TrimSpace(en)))
			out.WriteString(outer(b, false))
			return
		}
		out.WriteString(html.EscapeString(en))
	}, out.Write)
	return out.Bytes()
}

// Pieces lists a page's texts.
func Pieces(src []byte) []Piece {
	var out []Piece
	eachPiece(src, func(b []byte, attr string, line int) {
		if t := strings.Join(strings.Fields(html.UnescapeString(string(b))), " "); t != "" {
			out = append(out, Piece{Text: t, Attr: attr, Line: line})
		}
	}, func(b []byte) (int, error) { return len(b), nil })
	return out
}

// outer is the space a text begins or ends with, as one space or line break.
func outer(b []byte, front bool) string {
	t := bytes.TrimLeft(b, " \t\r\n")
	s := b[:len(b)-len(t)]
	if !front {
		s = b[len(bytes.TrimRight(b, " \t\r\n")):]
	}
	return string(s)
}

// eachPiece walks a page: say gets its texts, rest everything else.
func eachPiece(src []byte, say func(b []byte, attr string, line int), rest func([]byte) (int, error)) {
	line := 1
	pass := func(b []byte) { rest(b); line += bytes.Count(b, []byte("\n")) }
	for len(src) > 0 {
		i := bytes.IndexByte(src, '<')
		if i != 0 {
			if i < 0 {
				i = len(src)
			}
			if len(bytes.TrimSpace(src[:i])) > 0 {
				say(src[:i], "", line)
				line += bytes.Count(src[:i], []byte("\n"))
			} else {
				pass(src[:i])
			}
			src = src[i:]
			continue
		}
		if bytes.HasPrefix(src, []byte("<!--")) {
			end := bytes.Index(src, []byte("-->"))
			if end < 0 {
				end = len(src) - 3
			}
			pass(src[:end+3])
			src = src[end+3:]
			continue
		}
		end := tagEnd(src)
		tag := src[:end]
		src = src[end:]
		at := 0
		for _, m := range saidAttr.FindAllSubmatchIndex(tag, -1) {
			pass(tag[at:m[4]])
			say(tag[m[4]:m[5]], strings.Trim(strings.SplitN(string(tag[m[2]:m[3]]), "=", 2)[0], " \t\r\n"), line)
			at = m[5]
		}
		pass(tag[at:])
		for _, raw := range []string{"script", "style"} {
			if bytes.HasPrefix(tag, []byte("<"+raw)) {
				close := bytes.Index(src, []byte("</"+raw))
				if close < 0 {
					close = len(src)
				}
				pass(src[:close])
				src = src[close:]
			}
		}
	}
}

// tagEnd is where a tag closes; a ">" inside a quoted attribute does not.
func tagEnd(src []byte) int {
	var q byte
	for i, c := range src {
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '>':
			return i + 1
		}
	}
	return len(src)
}
