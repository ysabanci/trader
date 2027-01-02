package prop

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Leverage is how many times its margin a position may be worth on a programme's
// accounts, by the names Listed has: an instrument's own before its class's.
type Leverage struct {
	Of map[string]float64 `json:"of"`
	// Where is what some of the accounts have otherwise, each over the ones before it.
	Where []LeverageWhere `json:"where,omitempty"`
	// Note is what the numbers leave out, Source the page they are from and Read when.
	// Secondhand says that page is not the firm's own.
	Note       string `json:"note,omitempty"`
	Source     string `json:"source"`
	Read       string `json:"read"`
	Secondhand bool   `json:"secondhand,omitempty"`
}

// LeverageWhere is the funded accounts, those of a size and above, or both.
type LeverageWhere struct {
	Funded bool               `json:"funded,omitempty"`
	From   float64            `json:"from,omitempty"`
	Of     map[string]float64 `json:"of"`
}

// leverageRead is the day the firms' pages were read.
const leverageRead = "2027-01-02"

//go:embed leverage.txt
var leverageText string

type leverageRow struct {
	programs []string
	Leverage
}

var leverageRows = readLeverage(leverageText)

// readLeverage reads leverage.txt. What it cannot is a release's fault, found by the
// first test that runs.
func readLeverage(text string) map[string][]leverageRow {
	out, firm, all := map[string][]leverageRow{}, "", Leverage{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		rows := out[firm]
		name, titled := strings.CutPrefix(line, "## ")
		note, noted := strings.CutPrefix(line, "> ")
		names, numbers, row := strings.Cut(line, ": ")
		switch {
		case titled:
			firm, all = name, Leverage{Read: leverageRead}
		case line == "" || line[0] == '#':
		case strings.HasPrefix(line, "https://"):
			all.Source = line
		case line == "secondhand":
			all.Secondhand = true
		case noted && len(rows) == 0:
			all.Note = note
		case noted:
			rows[len(rows)-1].Note = note
		case !row:
			panic(fmt.Sprintf("prop: leverage.txt: %q", line))
		case names == "funded" || strings.HasPrefix(names, "from ") || strings.HasPrefix(names, "funded from "):
			w := LeverageWhere{Of: readRatios(numbers)}
			names, w.Funded = strings.CutPrefix(names, "funded")
			if from := strings.TrimPrefix(strings.TrimSpace(names), "from "); from != "" {
				w.From = readRatio(from)
			}
			last := &rows[len(rows)-1]
			last.Where = append(last.Where, w)
		default:
			r := leverageRow{programs: strings.Split(names, ", "), Leverage: all}
			r.Of = readRatios(numbers)
			out[firm] = append(rows, r)
		}
	}
	return out
}

// readRatios reads "forex 100, XAUUSD XAGUSD 20".
func readRatios(text string) map[string]float64 {
	of := map[string]float64{}
	for part := range strings.SplitSeq(text, ", ") {
		f := strings.Fields(part)
		for _, name := range f[:len(f)-1] {
			of[name] = readRatio(f[len(f)-1])
		}
	}
	return of
}

func readRatio(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		panic(fmt.Sprintf("prop: leverage.txt: %q", s))
	}
	return v
}

// LeverageOf is a programme's, nil where its firm says nothing of it.
func LeverageOf(firm, program string) *Leverage {
	for _, r := range leverageRows[firm] {
		if r.programs[0] == "*" || slices.Contains(r.programs, program) {
			return &r.Leverage
		}
	}
	return nil
}

// At is what holds on one of the accounts.
func (l *Leverage) At(funded bool, size float64) map[string]float64 {
	of := maps.Clone(l.Of)
	for _, w := range l.Where {
		if (funded || !w.Funded) && size >= w.From {
			maps.Copy(of, w.Of)
		}
	}
	return of
}

// LeverageIn finds, in what At gave, that of the instrument symbol refers to.
func LeverageIn(of map[string]float64, symbol string) (float64, bool) { return listedIn(of, symbol) }

// listedIn finds what m has for the instrument symbol refers to, by the name a broker
// lists it under, else by its class.
func listedIn[T any](m map[string]T, symbol string) (T, bool) {
	class, name := Listed(symbol)
	if v, ok := m[name]; ok && name != "" {
		return v, true
	}
	v, ok := m[class]
	return v, ok && class != ""
}
