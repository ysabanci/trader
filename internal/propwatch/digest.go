// Package propwatch reads the prop firms' own pages once a day and tells when
// one no longer says what the ready-made profiles do (prop.Presets).
//
// There is no parser per firm: twenty sites would mean twenty parsers to mend.
// A page is reduced to two things instead. Its prices, kept apart by where
// they stand — a data field's name, or "$" for a figure written with its
// currency sign — and the lines that state a rule. When a firm's numbers are
// confirmed that digest is the baseline, and the place our fees stand in is
// learned from it: FundedNext keeps all sixteen under "price", and nothing
// else. A fee that leaves its place, or a rule line that comes or goes, is
// what an administrator is asked to look at (the Sistem page).
package propwatch

import (
	"html"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Digest is what a firm's pages say, as far as the profiles go.
type Digest struct {
	// Prices holds the amounts found in each place, ascending, once each.
	Prices map[string][]float64 `json:"prices,omitempty"`
	// Rules holds the lines that state a rule, sorted.
	Rules []string `json:"rules,omitempty"`
	// Lacks holds what a firm's commission page no longer says of what our
	// costs stand on (prop.Firm.CostSays).
	Lacks []string `json:"lacks,omitempty"`
}

// lacks is what of says a page does not say.
func lacks(page string, says []string) []string {
	text := spaces.ReplaceAllString(tag.ReplaceAllString(plain(page), " "), " ")
	return slices.DeleteFunc(slices.Clone(says), func(s string) bool { return strings.Contains(text, s) })
}

func (d Digest) empty() bool { return len(d.Prices) == 0 && len(d.Rules) == 0 }

// written is the place of a price that stands in the text with its sign.
const written = "$"

const number = `(\d{1,3}(?:,\d{3})+(?:\.\d{1,2})?|\d+(?:\.\d{1,2})?)`

var (
	escapedChar = regexp.MustCompile(`(?i)\\+u00(22|3c|3e|26|2f|27)`)
	escapedGap  = regexp.MustCompile(`\\+[nrt]`)
	escaped     = regexp.MustCompile(`\\+(["'/])`)
	comment     = regexp.MustCompile(`(?s)<!--.*?-->`)
	tag         = regexp.MustCompile(`<[^>]*>`)
	invisible   = strings.NewReplacer("\u2066", "", "\u2069", "", "\u200b", "", "\u00a0", " ", "$$", "$")

	assigned = regexp.MustCompile(`^"?\s*[:=]\s*"?\s*[$€£]?\s?` + number)
	after    = regexp.MustCompile(`^\s*` + number)
	before   = regexp.MustCompile(number + `\s?$`)

	split = regexp.MustCompile(`<[^>]*>|["\n\r\t{}\[\]|]+`)
	rule  = regexp.MustCompile(`(?i)profit target|evaluation target|daily (?:loss|drawdown|pause|risk)|drawdown|max(?:imum)?\.? (?:overall |total |daily |trailing |static |sim |eod )*loss|stop.?out level|(?:trading|profitable) days|min(?:imum)?\.? days|days to pass|consistency|best day|loss limit`)
	code  = regexp.MustCompile(`[{};_\\]|=>|https?:|/.*/|\.(?:css|js)\b`)
	// figure is a value beside a label; a sentence says its number itself.
	figure   = regexp.MustCompile(`^(?:up to )?([$€£]?)\s?` + number + `\s?(%|k|days?|x)?(?: ?/ ?phase| [a-z]{1,12}){0,3}$`)
	word     = regexp.MustCompile(`^(?:none|no|n/a|not required|static|trailing|unlimited|eod|intraday|balance.based|equity.based)(?:$|[ (].{0,24}$)`)
	sentence = regexp.MustCompile(`\d\s?%|[$€£]\s?\d|\d+ (?:trading |profitable |calendar )?days?\b`)
	days     = regexp.MustCompile(`\bdays?\b`)
	spaces   = regexp.MustCompile(`\s+`)
)

// Read reduces a firm's pages to their digest. The pages' scripts are read
// too: most of these sites carry their price table as data.
func Read(pages ...string) Digest {
	prices := map[string]map[float64]bool{}
	rules := map[string]bool{}
	add := func(place, figure string) {
		v, err := strconv.ParseFloat(strings.ReplaceAll(figure, ",", ""), 64)
		if err != nil || v <= 0 {
			return
		}
		if prices[place] == nil {
			prices[place] = map[float64]bool{}
		}
		prices[place][v] = true
	}
	for _, page := range pages {
		s := plain(page)
		fields(s, add)
		signed(tag.ReplaceAllString(s, " "), func(figure string) { add(written, figure) })
		for _, line := range ruleLines(s) {
			rules[line] = true
		}
	}
	d := Digest{Prices: map[string][]float64{}, Rules: slices.Sorted(maps.Keys(rules))}
	for place, set := range prices {
		d.Prices[place] = slices.Sorted(maps.Keys(set))
	}
	return d
}

// merge puts two pages of one firm together.
func merge(a, b Digest) Digest {
	if a.empty() {
		return b
	}
	for place, list := range b.Prices {
		all := append(slices.Clone(a.Prices[place]), list...)
		slices.Sort(all)
		a.Prices[place] = slices.Compact(all)
	}
	a.Rules = append(slices.Clone(a.Rules), b.Rules...)
	slices.Sort(a.Rules)
	a.Rules = slices.Compact(a.Rules)
	return a
}

// fields finds the amounts a page keeps as data, under a name that speaks of
// money: "price":"540", data-price="$99", originalPrice:549.99. Scanned by
// hand, as is signed: these pages run to a megabyte each, and a pattern that
// may start at every letter took seconds over one.
func fields(s string, add func(name, figure string)) {
	low := strings.ToLower(s)
	if len(low) != len(s) {
		low = s // a letter whose lower case is longer would shift every place
	}
	name := func(c byte) bool {
		return c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for _, money := range []string{"price", "fee", "cost", "amount"} {
		for at := 0; ; {
			i := strings.Index(low[at:], money)
			if i < 0 {
				break
			}
			from := at + i
			to := from + len(money)
			at = to
			for from > 0 && name(s[from-1]) {
				from--
			}
			for to < len(s) && name(s[to]) {
				to++
			}
			if to-from > 48 {
				continue
			}
			if m := assigned.FindStringSubmatchIndex(s[to:min(len(s), to+40)]); m != nil && whole(s, to+m[2], to+m[3]) {
				add(s[from:to], s[to+m[2]:to+m[3]])
			}
		}
	}
}

// signed finds the amounts written with a currency sign, on either side.
func signed(s string, add func(figure string)) {
	for i, c := range s {
		if c != '$' && c != '€' && c != '£' {
			continue
		}
		next := i + len(string(c))
		if m := after.FindStringSubmatchIndex(s[next:min(len(s), next+30)]); m != nil {
			if whole(s, next+m[2], next+m[3]) {
				add(s[next+m[2] : next+m[3]])
			}
			continue
		}
		start := max(0, i-16)
		if m := before.FindStringSubmatchIndex(s[start:i]); m != nil && whole(s, start+m[2], start+m[3]) {
			add(s[start+m[2] : start+m[3]])
		}
	}
}

// plain undoes the escaping a page's embedded data carries, so a price table
// inside a script reads like one in an attribute.
func plain(s string) string {
	s = escapedChar.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.ParseUint(m[len(m)-2:], 16, 8)
		return string(rune(n))
	})
	s = escapedGap.ReplaceAllString(s, "\n")
	s = escaped.ReplaceAllString(s, "$1")
	s = comment.ReplaceAllString(s, "")
	return invisible.Replace(html.UnescapeString(s))
}

// whole says the figure at from:to is a number of its own and not part of a
// longer one: the 1.25 of 1.256, the 40 of 1,240.
func whole(s string, from, to int) bool {
	digit := func(i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }
	point := func(i int) bool { return i >= 0 && i < len(s) && (s[i] == '.' || s[i] == ',') }
	return !digit(to) && !(point(to) && digit(to+1)) && !digit(from-1) && !(point(from-1) && digit(from-2))
}

// ruleLines lists what a page says of its rules: a label with the figures
// beside it, or a sentence that states one.
func ruleLines(s string) []string {
	var parts []string
	for _, p := range split.Split(s, -1) {
		p = strings.Trim(spaces.ReplaceAllString(p, " "), " ,:;·–—-")
		if p != "" {
			parts = append(parts, p)
		}
	}
	const label, long = 60, 400
	var out []string
	for i, p := range parts {
		if len(p) > long || !hinted(p) || !rule.MatchString(p) || code.MatchString(p) {
			continue
		}
		line := strings.ToLower(p)
		if len(p) > label {
			if sentence.MatchString(line) {
				out = append(out, line)
			}
			continue
		}
		if strings.HasSuffix(line, "?") || strings.Count(line, " ") > 6 {
			continue // a question or a heading; what follows is not its value
		}
		var values []string
		kind := ""
		reach := 14
		if !strings.Contains(p, " ") {
			reach = 1 // a data field's name: its value or nothing
		}
		for _, v := range parts[i+1 : min(len(parts), i+1+reach)] {
			if len(v) <= label && hinted(v) && rule.MatchString(v) {
				break // the next label's
			}
			v = strings.ToLower(v)
			k := kindOf(v)
			// A count is a rule only of days; elsewhere it is a page's own
			// numbering.
			if k == "" || k == "n" && !days.MatchString(line) {
				continue
			}
			if kind != "" && k != kind || k == "payout" {
				break // another column: a price after the percentages
			}
			kind = k
			if values = append(values, v); len(values) == 6 {
				break
			}
		}
		if len(values) > 0 {
			out = append(out, line+": "+strings.Join(values, " · "))
		} else if sentence.MatchString(line) {
			out = append(out, line)
		}
	}
	return out
}

// hinted is the cheap look before rule's costly one.
func hinted(p string) bool {
	for _, w := range []string{"rofit", "arget", "oss", "rawdown", "ays", "evel", "onsistency", "est day", "est Day", "OSS", "RAWDOWN", "ARGET", "AYS", "ONSISTENCY", "aily", "AILY"} {
		if strings.Contains(p, w) {
			return true
		}
	}
	return false
}

// kindOf tells a percentage from an amount, a count and a word; "" is none of
// them, such as an account's size or an image's width.
func kindOf(v string) string {
	if len(v) > 28 {
		return ""
	}
	if m := figure.FindStringSubmatch(v); m != nil {
		switch {
		case m[3] == "%":
			return "%"
		case m[3] == "k":
			return ""
		case m[1] != "" || strings.Contains(m[2], ","):
			// A rule's amount is round; $13,207 is somebody's payout and $0
			// an activation fee.
			if n, _ := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", ""), 64); n == 0 || math.Mod(n, 25) != 0 {
				return "payout"
			}
			return "$"
		case len(m[2]) > 2:
			return ""
		}
		return "n"
	}
	if word.MatchString(v) {
		return "w"
	}
	return ""
}

/* ── comparing ──────────────────────────────────────────────────────────── */

// Gone is a fee we publish that its page no longer shows.
type Gone struct {
	Fee float64 `json:"fee"`
	// Near is what the same place holds now and did not before, the closest
	// first: most likely the new fee.
	Near []float64 `json:"near,omitempty"`
}

// Report is how a firm's pages differ from the day its numbers were confirmed.
type Report struct {
	Gone []Gone `json:"gone,omitempty"`
	// New is a price new to the field ours stand in, beside no loss of ours:
	// another size, a dearer add-on, or one of two equal fees that moved.
	New     []float64 `json:"new,omitempty"`
	Added   []string  `json:"added,omitempty"`
	Removed []string  `json:"removed,omitempty"`
	// Unread is the fees the pages did not show even when confirmed; only an
	// eye can check them.
	Unread []float64 `json:"unread,omitempty"`
	// Costs is what the firm's commission page has stopped saying.
	Costs []string `json:"costs,omitempty"`
}

// Changed says there is something to look at.
func (r Report) Changed() bool {
	return len(r.Gone)+len(r.New)+len(r.Added)+len(r.Removed)+len(r.Costs) > 0
}

// Compare lays the pages as they are now over the baseline.
func Compare(fees []float64, base, now Digest) Report {
	var r Report
	places := learn(fees, base.Prices)
	used := map[string]bool{}
	fresh := map[string][]float64{}
	for _, place := range places {
		if !used[place] {
			used[place] = true
			fresh[place] = minus(now.Prices[place], base.Prices[place])
		}
	}
	var gone []float64
	for _, fee := range fees {
		place, ok := places[fee]
		switch {
		case !ok:
			r.Unread = append(r.Unread, fee)
		case !slices.Contains(now.Prices[place], fee):
			gone = append(gone, fee)
		}
	}
	// A site rebuilt with the same prices keeps them all somewhere else.
	if len(gone) > 0 && moved(fees, places, now.Prices) {
		gone, fresh = nil, nil
	}
	taken := map[float64]bool{}
	for _, fee := range gone {
		g := Gone{Fee: fee, Near: near(fee, fresh[places[fee]])}
		for _, v := range g.Near {
			taken[v] = true
		}
		r.Gone = append(r.Gone, g)
	}
	for place, list := range fresh {
		if place == written {
			continue // payouts and testimonials change by the day
		}
		for _, v := range list {
			if !taken[v] {
				r.New = append(r.New, v)
				taken[v] = true
			}
		}
	}
	sort.Float64s(r.New)
	r.Added, r.Removed = lines(now.Rules, base.Rules), lines(base.Rules, now.Rules)
	r.Costs = lines(now.Lacks, base.Lacks)
	return r
}

// learn finds where a page keeps our fees: the place that holds the most of
// them, then the one that holds the most of the rest. A data field is taken
// over the running text, and a place with less else in it over one with more.
func learn(fees []float64, prices map[string][]float64) map[float64]string {
	out := map[float64]string{}
	left := slices.Clone(fees)
	names := slices.Sorted(maps.Keys(prices))
	for len(left) > 0 {
		best, most := "", 0
		for _, name := range names {
			n := 0
			for _, f := range left {
				if slices.Contains(prices[name], f) {
					n++
				}
			}
			better := n > most || n == most && n > 0 &&
				(best == written || name != written && len(prices[name]) < len(prices[best]))
			if better {
				best, most = name, n
			}
		}
		if most == 0 {
			break
		}
		rest := left[:0]
		for _, f := range left {
			if slices.Contains(prices[best], f) {
				out[f] = best
			} else {
				rest = append(rest, f)
			}
		}
		left = rest
	}
	return out
}

// moved says every fee that had a place has one now, all in the same data
// field or all in the text as before.
func moved(fees []float64, places map[float64]string, prices map[string][]float64) bool {
	var had []float64
	fromText := false
	for _, f := range fees {
		if p, ok := places[f]; ok {
			had = append(had, f)
			fromText = fromText || p == written
		}
	}
	if len(had) < 3 {
		return false // one or two figures turn up anywhere
	}
	for name, list := range prices {
		if name == written && !fromText {
			continue
		}
		if !slices.ContainsFunc(had, func(f float64) bool { return !slices.Contains(list, f) }) {
			return true
		}
	}
	return false
}

func minus(a, b []float64) []float64 {
	var out []float64
	for _, v := range a {
		if !slices.Contains(b, v) {
			out = append(out, v)
		}
	}
	return out
}

func lines(a, b []string) []string {
	var out []string
	for _, v := range a {
		if !slices.Contains(b, v) {
			out = append(out, v)
		}
	}
	return out
}

// near picks up to three of the candidates that could be fee's successor.
func near(fee float64, list []float64) []float64 {
	far := func(v float64) float64 { return math.Abs(math.Log(v / fee)) }
	var out []float64
	for _, v := range list {
		if far(v) < math.Ln2 {
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return far(out[i]) < far(out[j]) })
	return out[:min(3, len(out))]
}
