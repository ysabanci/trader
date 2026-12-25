package lang

import (
	"html"
	"strings"
)

// What the completeness test reads the panel with.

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

// StyleTexts lists the words a style sheet writes itself.
func StyleTexts(src []byte) []string {
	var out []string
	for _, m := range styleText.FindAllSubmatch(src, -1) {
		out = append(out, string(m[2]))
	}
	return out
}

// Piece is one text of a page: between two tags, or in an attribute.
type Piece struct {
	Text string
	Attr string
	Line int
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
