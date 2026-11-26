package xlsx

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
	"time"
)

// build zips the given parts into a workbook.
func build(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`

func workbook(pr string, sheets ...string) map[string]string {
	var wb, rels strings.Builder
	wb.WriteString(`<workbook ` + ns + `>` + pr + `<sheets>`)
	rels.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	parts := map[string]string{}
	for i := 0; i+1 < len(sheets); i += 2 {
		id := "rId" + string(rune('1'+i/2))
		file := "worksheets/sheet" + string(rune('1'+i/2)) + ".xml"
		wb.WriteString(`<sheet name="` + sheets[i] + `" sheetId="1" r:id="` + id + `"/>`)
		rels.WriteString(`<Relationship Id="` + id + `" Target="` + file + `"/>`)
		parts["xl/"+file] = `<worksheet ` + ns + `><sheetData>` + sheets[i+1] + `</sheetData></worksheet>`
	}
	wb.WriteString(`</sheets></workbook>`)
	rels.WriteString(`</Relationships>`)
	parts["xl/workbook.xml"] = wb.String()
	parts["xl/_rels/workbook.xml.rels"] = rels.String()
	return parts
}

// The template is written by a library: strings inline, formulas with no
// cached value.
func TestInlineStrings(t *testing.T) {
	parts := workbook("", "Journal",
		`<row r="4"><c r="A4" t="inlineStr"><is><t>No</t></is></c><c r="B4" t="inlineStr"><is><t>Tarih</t></is></c></row>`+
			`<row r="5"><c r="A5"><f>IF(B5="","",ROW()-4)</f></c><c r="B5"><v>46308</v></c><c r="D5"><v>0.6284722222222222</v></c><c r="F5" t="inlineStr"><is><t>XAUUSD</t></is></c></row>`)
	b, err := Read(build(t, parts))
	if err != nil {
		t.Fatal(err)
	}
	s := b.Sheet(" journal ")
	if s == nil {
		t.Fatal("Journal sayfası yok")
	}
	if got := s.Cell(4, 2).Text; got != "Tarih" {
		t.Errorf("B4 = %q", got)
	}
	if c := s.Cell(5, 1); !c.Empty() || c.Formula != `IF(B5="","",ROW()-4)` {
		t.Errorf("A5 = %+v", c)
	}
	if c := s.Cell(5, 2); !c.IsNum || c.Num != 46308 {
		t.Errorf("B5 = %+v", c)
	}
	if got := b.Clock(s.Cell(5, 2).Num + s.Cell(5, 4).Num); !got.Equal(time.Date(2026, 10, 13, 15, 5, 0, 0, time.UTC)) {
		t.Errorf("tarih+saat = %v", got)
	}
	if s.Cell(5, 3) != (Cell{}) || s.Rows() != 5 {
		t.Errorf("boş hücre ya da satır sayısı yanlış: %+v %d", s.Cell(5, 3), s.Rows())
	}
}

// Excel itself writes strings to a shared table, sometimes in formatted
// runs, leaves out row and cell references it can infer, and caches what
// formulas computed.
func TestSharedStringsAsExcelSaves(t *testing.T) {
	parts := workbook(`<workbookPr date1904="1"/>`, "Başla", `<row><c t="s"><v>0</v></c></row>`, "Backtest",
		`<row><c t="s"><v>1</v></c><c t="s"><v>0</v></c><c><v>2.5</v></c></row>`+
			`<row r="3"><c r="C3" t="str"><f>A1&amp;"x"</f><v>Paritex</v></c><c r="D3" t="b"><v>1</v></c><c r="E3" t="e"><v>#N/A</v></c></row>`)
	parts["xl/sharedStrings.xml"] = `<sst ` + ns + `><si><t xml:space="preserve"> Parite </t></si><si><r><t>Kural </t></r><r><rPr><b/></rPr><t>sürümü</t></r><rPh><t>ignored</t></rPh></si></sst>`
	b, err := Read(build(t, parts))
	if err != nil {
		t.Fatal(err)
	}
	s := b.Sheet("BACKTEST")
	if got := s.Cell(1, 1).Text; got != "Kural sürümü" {
		t.Errorf("zengin metin = %q", got)
	}
	if got := s.Cell(1, 2).Text; got != " Parite " {
		t.Errorf("boşluk korunmalı: %q", got)
	}
	if c := s.Cell(1, 3); !c.IsNum || c.Num != 2.5 {
		t.Errorf("C1 = %+v", c)
	}
	if c := s.Cell(3, 3); c.Text != "Paritex" || c.IsNum {
		t.Errorf("formül metni = %+v", c)
	}
	if s.Cell(3, 4).Text != "TRUE" || s.Cell(3, 5).Text != "#N/A" {
		t.Errorf("mantıksal/hata = %+v %+v", s.Cell(3, 4), s.Cell(3, 5))
	}
	if !b.Date1904 || !b.Clock(0).Equal(time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("1904 tarih sistemi okunmadı")
	}
}

func TestRejects(t *testing.T) {
	if _, err := Read([]byte("not a zip")); err == nil {
		t.Error("zip olmayan dosya kabul edildi")
	}
	if _, err := Read(build(t, map[string]string{"word/document.xml": "<x/>"})); err == nil {
		t.Error("çalışma kitabı olmayan zip kabul edildi")
	}
	parts := workbook("", "S", `<row r="1"><c r="A1" t="s"><v>7</v></c></row>`)
	if _, err := Read(build(t, parts)); err == nil {
		t.Error("metin tablosunda olmayan metin kabul edildi")
	}
	parts = workbook("", "S", `<row r="20001"><c r="A20001"><v>1</v></c></row>`)
	if _, err := Read(build(t, parts)); err == nil {
		t.Error("satır sınırı aşıldı")
	}
}

// A part bigger than the limit is refused even when it compresses to almost
// nothing.
func TestZipBomb(t *testing.T) {
	big := `<row r="1"><c r="A1"><v>1</v></c></row>` + strings.Repeat(" ", maxPart)
	parts := workbook("", "S", big)
	if _, err := Read(build(t, parts)); err == nil || !strings.Contains(err.Error(), "çok büyük") {
		t.Errorf("büyük parça: %v", err)
	}
}

func TestColIndex(t *testing.T) {
	for in, want := range map[string]int{"A": 1, "Z": 26, "AA": 27, "AF": 32, "AJ": 36, "a": 0} {
		if got := ColIndex(in); got != want {
			t.Errorf("%s = %d, istenen %d", in, got, want)
		}
	}
}
