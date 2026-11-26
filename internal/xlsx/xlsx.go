// Package xlsx reads the cell values of an Excel workbook: enough to import
// the trader's own journal workbook, with nothing but the standard library.
//
// It reads what a cell holds, not what it would compute: a formula's value
// is the one the program that saved the file cached, and a file written by a
// library that does not compute (the journal template is one) has none.
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"time"
)

// Limits on what a workbook may unpack to. An xlsx is a zip, and a small zip
// can claim to hold gigabytes.
const (
	maxPart = 32 << 20 // one XML part, uncompressed
	MaxRows = 20000
	MaxCols = 256
)

// Cell is one cell's value. Text is set for every value, numbers included,
// as the file writes them; Num and IsNum only for a number.
type Cell struct {
	Text    string
	Num     float64
	IsNum   bool
	Formula string
}

// Empty reports whether the cell holds no value. A formula without a cached
// result is empty.
func (c Cell) Empty() bool { return strings.TrimSpace(c.Text) == "" }

// Sheet is one worksheet, its cells addressed from 1 as Excel does.
type Sheet struct {
	Name  string
	cells map[int]map[int]Cell
	rows  int
}

// Rows is the last row that holds a cell.
func (s *Sheet) Rows() int { return s.rows }

// Cell returns the cell at a row and column, both from 1; an empty one when
// there is none.
func (s *Sheet) Cell(row, col int) Cell { return s.cells[row][col] }

// Book is a workbook's sheets, in the order the workbook lists them.
type Book struct {
	Sheets []*Sheet
	// Date1904 is the Mac epoch: day 0 is 1904-01-01 instead of 1899-12-30.
	Date1904 bool
}

// Sheet returns the sheet of that name, ignoring case and surrounding space;
// nil when the workbook has none.
func (b *Book) Sheet(name string) *Sheet {
	for _, s := range b.Sheets {
		if strings.EqualFold(strings.TrimSpace(s.Name), strings.TrimSpace(name)) {
			return s
		}
	}
	return nil
}

// Clock turns a date serial into the wall-clock time it names, in UTC. Excel
// stores no zone: the serial is the day and time as typed.
func (b *Book) Clock(serial float64) time.Time {
	epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if b.Date1904 {
		epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	// Rounded to the second: a time of day is a fraction of a day and comes
	// back a hair short of the minute it was typed as.
	return epoch.Add(time.Duration(math.Round(serial*86400)) * time.Second)
}

// ColIndex turns column letters into a column number: A is 1, AA is 27.
func ColIndex(letters string) int {
	n := 0
	for _, r := range letters {
		if r < 'A' || r > 'Z' {
			return 0
		}
		n = n*26 + int(r-'A'+1)
	}
	return n
}

// splitRef splits a cell reference such as "AB12" into its column and row.
func splitRef(ref string) (col, row int) {
	i := 0
	for i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z' {
		i++
	}
	col = ColIndex(ref[:i])
	row, err := strconv.Atoi(ref[i:])
	if err != nil {
		row = 0
	}
	return col, row
}

// Read parses a workbook held in memory.
func Read(data []byte) (*Book, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("dosya bir Excel çalışma kitabı (.xlsx) değil")
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[strings.TrimPrefix(f.Name, "/")] = f
	}
	part := func(name string) ([]byte, error) {
		f := files[name]
		if f == nil {
			return nil, nil
		}
		if f.UncompressedSize64 > maxPart {
			return nil, fmt.Errorf("%s çok büyük", name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		// The header's size can lie; the reader cannot.
		b, err := io.ReadAll(io.LimitReader(rc, maxPart+1))
		if err != nil {
			return nil, err
		}
		if len(b) > maxPart {
			return nil, fmt.Errorf("%s çok büyük", name)
		}
		return b, nil
	}

	wbData, err := part("xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	if wbData == nil {
		return nil, errors.New("dosya bir Excel çalışma kitabı (.xlsx) değil")
	}
	var wb struct {
		Pr struct {
			Date1904 string `xml:"date1904,attr"`
		} `xml:"workbookPr"`
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wbData, &wb); err != nil {
		return nil, fmt.Errorf("çalışma kitabı okunamadı: %w", err)
	}
	relData, err := part("xl/_rels/workbook.xml.rels")
	if err != nil {
		return nil, err
	}
	var rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if relData != nil {
		if err := xml.Unmarshal(relData, &rels); err != nil {
			return nil, fmt.Errorf("çalışma kitabı okunamadı: %w", err)
		}
	}
	targets := map[string]string{}
	for _, r := range rels.Rel {
		t := r.Target
		if strings.HasPrefix(t, "/") {
			t = strings.TrimPrefix(t, "/")
		} else {
			t = path.Join("xl", t)
		}
		targets[r.ID] = t
	}

	ssData, err := part("xl/sharedStrings.xml")
	if err != nil {
		return nil, err
	}
	shared, err := sharedStrings(ssData)
	if err != nil {
		return nil, err
	}

	book := &Book{Date1904: wb.Pr.Date1904 == "1" || wb.Pr.Date1904 == "true"}
	for _, s := range wb.Sheets {
		data, err := part(targets[s.RID])
		if err != nil {
			return nil, err
		}
		if data == nil {
			continue // a chart sheet, or a broken link: no cells to read
		}
		sh, err := readSheet(s.Name, data, shared)
		if err != nil {
			return nil, fmt.Errorf("%s sayfası okunamadı: %w", s.Name, err)
		}
		book.Sheets = append(book.Sheets, sh)
	}
	return book, nil
}

// richText is a string as the file stores it: plain, or in formatted runs.
// Phonetic guides (rPh) are not part of the text.
type richText struct {
	T string `xml:"t"`
	R []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (r richText) String() string {
	if len(r.R) == 0 {
		return r.T
	}
	var b strings.Builder
	b.WriteString(r.T)
	for _, run := range r.R {
		b.WriteString(run.T)
	}
	return b.String()
}

func sharedStrings(data []byte) ([]string, error) {
	if data == nil {
		return nil, nil
	}
	var sst struct {
		SI []richText `xml:"si"`
	}
	if err := xml.Unmarshal(data, &sst); err != nil {
		return nil, fmt.Errorf("metin tablosu okunamadı: %w", err)
	}
	out := make([]string, len(sst.SI))
	for i, si := range sst.SI {
		out[i] = si.String()
	}
	return out, nil
}

type xmlCell struct {
	Ref string    `xml:"r,attr"`
	T   string    `xml:"t,attr"`
	F   *string   `xml:"f"`
	V   *string   `xml:"v"`
	Is  *richText `xml:"is"`
}

type xmlRow struct {
	R int       `xml:"r,attr"`
	C []xmlCell `xml:"c"`
}

// readSheet reads a worksheet row by row, so a large one is never held as a
// tree.
func readSheet(name string, data []byte, shared []string) (*Sheet, error) {
	sh := &Sheet{Name: name, cells: map[int]map[int]Cell{}}
	dec := xml.NewDecoder(bytes.NewReader(data))
	prev := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "row" {
			continue
		}
		var row xmlRow
		if err := dec.DecodeElement(&row, &se); err != nil {
			return nil, err
		}
		rn := row.R
		if rn <= 0 {
			rn = prev + 1 // the row number is optional: then it is the next one
		}
		prev = rn
		if rn > MaxRows {
			return nil, fmt.Errorf("en fazla %d satır okunur", MaxRows)
		}
		col := 0
		for _, c := range row.C {
			if c.Ref != "" {
				col, _ = splitRef(c.Ref)
			} else {
				col++
			}
			if col <= 0 || col > MaxCols {
				continue
			}
			cell, err := value(c, shared)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", c.Ref, err)
			}
			if cell.Empty() && cell.Formula == "" {
				continue
			}
			if sh.cells[rn] == nil {
				sh.cells[rn] = map[int]Cell{}
			}
			sh.cells[rn][col] = cell
			if rn > sh.rows {
				sh.rows = rn
			}
		}
	}
	return sh, nil
}

func value(c xmlCell, shared []string) (Cell, error) {
	var cell Cell
	if c.F != nil {
		cell.Formula = strings.TrimSpace(*c.F)
	}
	v := ""
	if c.V != nil {
		v = *c.V
	}
	switch c.T {
	case "s":
		if v == "" {
			return cell, nil
		}
		i, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || i < 0 || i >= len(shared) {
			return cell, errors.New("metin tablosunda olmayan bir metne işaret ediyor")
		}
		cell.Text = shared[i]
	case "inlineStr":
		if c.Is != nil {
			cell.Text = c.Is.String()
		}
	case "str", "e", "d":
		cell.Text = v // a formula's text, an error such as #N/A, an ISO date
	case "b":
		cell.Text = map[string]string{"1": "TRUE", "0": "FALSE"}[strings.TrimSpace(v)]
	default: // "n", or absent: a number
		cell.Text = v
		if s := strings.TrimSpace(v); s != "" {
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				cell.Num, cell.IsNum = f, true
			}
		}
	}
	return cell, nil
}
