package propwatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"trader/internal/health"
	"trader/internal/news"
	"trader/internal/prop"
	"trader/internal/store"
)

const (
	// readEvery is how often a firm's pages are read. Rules change by the
	// month; a day is soon enough and one request a page is no burden.
	readEvery = 24 * time.Hour
	// firstAfter leaves the start to what people are waiting for.
	firstAfter = 3 * time.Minute
	// confirmEvery is how long a number no program can read may go without an
	// eye on it.
	confirmEvery = 30 * 24 * time.Hour
	// failingAfter is how long a firm's pages may refuse before it is a matter
	// for the administrator: a site is down for a day now and then.
	failingAfter = 3 * 24 * time.Hour
	// maxPage bounds one page; the largest of them is 1.3 MB.
	maxPage = 4 << 20
	agent   = "trader-terminal"
)

// Watcher reads the firms' pages and holds them to the programmes on offer.
type Watcher struct {
	store *store.Store
	hc    *http.Client
	now   func() time.Time

	// Pause is the wait between two requests.
	Pause time.Duration
	// Mirror is a test's stand-in for the internet: https://firm.com/rules is
	// read from Mirror + "/firm.com/rules".
	Mirror string
	// Notify is told, once, of a firm whose pages changed.
	Notify func(string)

	reading sync.Mutex // one firm at a time
	robots  map[string]robots

	mu      sync.Mutex // guards what follows
	firms   map[string]store.PropFirm
	edits   map[string]prop.Preset    // by key
	marks   map[string]store.PropMark // by key, of a firm and a kind
	running bool

	kick chan struct{}
}

func key(firm, program string) string { return firm + "\x00" + program }

// New returns a watcher that starts from what was stored.
func New(st *store.Store) (*Watcher, error) {
	w := &Watcher{store: st, hc: news.GuardedClient(30 * time.Second), now: time.Now, Pause: 5 * time.Second,
		robots: map[string]robots{}, edits: map[string]prop.Preset{}, marks: map[string]store.PropMark{}, kick: make(chan struct{}, 1)}
	var err error
	if w.firms, err = st.PropFirms(); err != nil {
		return nil, err
	}
	saved, err := st.PropPrograms()
	if err != nil {
		return nil, err
	}
	for _, s := range saved {
		var p prop.Preset
		if err := json.Unmarshal([]byte(s.Data), &p); err != nil {
			log.Printf("prop kuralları: %s %s düzeltmesi okunamadı: %v", s.Firm, s.Program, err)
			continue
		}
		w.edits[key(s.Firm, s.Program)] = p
	}
	marks, err := st.PropMarks()
	if err != nil {
		return nil, err
	}
	for _, m := range marks {
		w.marks[key(m.Firm, m.Kind)] = m
	}
	return w, nil
}

/* ── what is on offer ───────────────────────────────────────────────────── */

// Presets is the programmes as the panel offers them: the built-in ones with
// the administrator's corrections over them, each with how its firm's pages
// stand.
func (w *Watcher) Presets() []prop.Preset {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.presets()
}

func (w *Watcher) presets() []prop.Preset {
	list := prop.Presets()
	reports := map[string]Report{}
	for i, p := range list {
		// A correction outlives an update of the program only while it is the
		// newer reading of the two.
		if e, ok := w.edits[key(p.Firm, p.Program)]; ok && e.Read >= p.Read {
			funded := p.Phases[len(p.Phases)-1]
			// An hour put in by hand is not assumed any more.
			if r := e.Rules; r.ResetHour != p.Rules.ResetHour || r.ResetMinute != p.Rules.ResetMinute || r.ResetZone != p.Rules.ResetZone {
				p.AssumedReset = false
			}
			p.Rules, p.Phases, p.Sizes, p.Read = e.Rules, prop.Funded(e.Phases, funded), e.Sizes, e.Read
			list[i] = p
		}
	}
	for i, p := range list {
		f, ok := w.firms[p.Firm]
		if !ok || f.Checked.IsZero() {
			continue
		}
		r, done := reports[p.Firm]
		if !done {
			r = report(f, fees(list, p.Firm))
			reports[p.Firm] = r
		}
		if day := f.Checked.Format(time.DateOnly); r.Changed() {
			list[i].Changed = true
		} else if day > p.Read {
			list[i].Checked = day
		}
	}
	return list
}

// fees is every fee published for a firm, once each.
func fees(list []prop.Preset, firm string) []float64 {
	var out []float64
	for _, p := range list {
		if p.Firm != firm {
			continue
		}
		for _, s := range p.Sizes {
			if s.Fee > 0 && !slices.Contains(out, s.Fee) {
				out = append(out, s.Fee)
			}
		}
	}
	return out
}

func report(f store.PropFirm, published []float64) Report {
	return Compare(published, decode(f.Baseline), decode(f.Seen))
}

func decode(s string) Digest {
	var d Digest
	if s != "" {
		_ = json.Unmarshal([]byte(s), &d) // written by encode
	}
	return d
}

func encode(d Digest) string {
	b, _ := json.Marshal(d) // numbers and strings; it cannot fail
	return string(b)
}

/* ── reading ────────────────────────────────────────────────────────────── */

// Run reads each firm once a day until ctx ends. What was read when is
// stored, so a restart neither reads everything again nor skips a day.
func (w *Watcher) Run(ctx context.Context) {
	t := time.NewTimer(firstAfter)
	defer t.Stop()
	for {
		within := readEvery
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-w.kick:
			within = 0
		}
		w.CheckAll(ctx, within)
		t.Reset(time.Hour)
	}
}

// Kick has Run read every firm now. A reading already asked for is enough.
func (w *Watcher) Kick() {
	select {
	case w.kick <- struct{}{}:
	default:
	}
}

// CheckAll reads every firm not read within the given time; 0 reads all of
// them. A second call while one runs does nothing.
func (w *Watcher) CheckAll(ctx context.Context, within time.Duration) {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.running = false
		w.mu.Unlock()
	}()

	var news []string
	read := 0
	for _, f := range prop.Firms() {
		if f.Manual != "" || ctx.Err() != nil {
			continue
		}
		w.mu.Lock()
		tried := w.firms[f.Name].Tried
		w.mu.Unlock()
		if within > 0 && w.now().Sub(tried) < within {
			continue
		}
		if read++; read > 1 && !wait(ctx, w.Pause) {
			break
		}
		msg, err := w.check(ctx, f, w.Pause)
		if err != nil {
			log.Printf("prop kuralları: %s okunamadı: %v", f.Name, err)
		}
		if msg != "" {
			news = append(news, msg)
		}
	}
	if read > 0 {
		log.Printf("prop kuralları: %d firmanın sayfası okundu · %s", read, w.Health(w.now().UTC()).Detail)
	}
	w.tell(news)
}

// Check reads one firm now.
func (w *Watcher) Check(ctx context.Context, firm string) error {
	f, err := find(firm)
	if err != nil {
		return err
	}
	if f.Manual != "" {
		return errors.New(f.Manual + "; elle bakılıyor")
	}
	msg, err := w.check(ctx, f, w.Pause/5) // somebody is waiting
	if msg != "" {
		w.tell([]string{msg})
	}
	return err
}

func find(firm string) (prop.Firm, error) {
	for _, f := range prop.Firms() {
		if f.Name == firm {
			return f, nil
		}
	}
	return prop.Firm{}, fmt.Errorf("firma bulunamadı: %s", firm)
}

func (w *Watcher) tell(news []string) {
	if len(news) > 0 && w.Notify != nil {
		w.Notify("Prop kuralları değişmiş olabilir:\n" + strings.Join(news, "\n") + "\nSistem → Prop firma kuralları")
	}
}

// check reads a firm's pages and stores what they say. The message is for a
// change the administrator has not been told of.
func (w *Watcher) check(ctx context.Context, f prop.Firm, pause time.Duration) (msg string, err error) {
	w.reading.Lock()
	defer w.reading.Unlock()
	d, readErr := w.read(ctx, f, pause)
	if ctx.Err() != nil {
		return "", ctx.Err() // stopping, not failing
	}
	now := w.now().UTC()

	w.mu.Lock()
	defer w.mu.Unlock()
	st := w.firms[f.Name]
	st.Firm, st.Tried = f.Name, now
	list := w.presets()
	published := fees(list, f.Name)
	base := decode(st.Baseline)
	if readErr == nil && !base.empty() && barred(published, base, d) {
		readErr = errors.New("sayfa beklenen içerikle gelmedi (engel ya da boş sayfa)")
	}
	if readErr != nil {
		st.Err = readErr.Error()
		if st.Failing.IsZero() {
			st.Failing = now
		}
		return "", errors.Join(readErr, w.save(st))
	}
	st.Seen, st.Checked, st.Failing, st.Err = encode(d), now, time.Time{}, ""
	// The first reading is what the numbers were taken from; so is the first
	// after an update of the program brought newer ones.
	if read := readOn(prop.Presets(), f.Name); base.empty() || read.After(st.Confirmed) {
		st.Baseline, st.Confirmed = st.Seen, read
	}
	r := report(st, published)
	switch {
	case !r.Changed():
		st.Told = time.Time{}
	case st.Told.IsZero():
		st.Told = now
		msg = "• " + f.Name + ": " + summary(r, list, f.Name)
	}
	return msg, w.save(st)
}

// barred says a page answered with something other than itself: a check for
// robots, a notice. None of our fees is on it and hardly a rule.
func barred(published []float64, base, now Digest) bool {
	for _, place := range learn(published, base.Prices) {
		for _, fee := range published {
			if slices.Contains(now.Prices[place], fee) {
				return false
			}
		}
	}
	kept := len(base.Rules) - len(lines(base.Rules, now.Rules))
	return len(base.Rules) > 0 && kept*3 < len(base.Rules)
}

// readOn is the latest day a firm's numbers were read by hand.
func readOn(list []prop.Preset, firm string) time.Time {
	latest := ""
	for _, p := range list {
		if p.Firm == firm {
			latest = max(latest, p.Read)
		}
	}
	t, _ := time.Parse(time.DateOnly, latest)
	return t
}

// save keeps a firm's state; w.mu is held.
func (w *Watcher) save(st store.PropFirm) error {
	w.firms[st.Firm] = st
	return w.store.SavePropFirm(st)
}

// summary is a change in a few words, for a message.
func summary(r Report, list []prop.Preset, firm string) string {
	var out []string
	for _, g := range r.Gone {
		where := ""
		for _, p := range list {
			for _, s := range p.Sizes {
				if p.Firm == firm && s.Fee == g.Fee && where == "" {
					where = fmt.Sprintf("%s %gK ", p.Program, s.InitialBalance/1000)
				}
			}
		}
		line := fmt.Sprintf("%sücreti %g", where, g.Fee)
		if len(g.Near) > 0 {
			line += fmt.Sprintf(" → %g", g.Near[0])
		} else {
			line += " sayfada yok"
		}
		out = append(out, line)
	}
	if len(out) > 3 {
		out = append(out[:3], fmt.Sprintf("%d ücret daha", len(out)-3))
	}
	if n := len(r.New); n > 0 {
		out = append(out, fmt.Sprintf("%d yeni fiyat", n))
	}
	if n := len(r.Added) + len(r.Removed); n > 0 {
		out = append(out, fmt.Sprintf("%d kural satırı", n))
	}
	if len(r.Costs) > 0 {
		out = append(out, "komisyon")
	}
	return strings.Join(out, ", ")
}

func wait(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// read fetches a firm's pages, one after the other, and digests them.
func (w *Watcher) read(ctx context.Context, f prop.Firm, pause time.Duration) (Digest, error) {
	var out Digest
	for i, page := range f.Pages {
		if i > 0 && !wait(ctx, pause) {
			return out, ctx.Err()
		}
		u, err := url.Parse(page)
		if err != nil {
			return out, err
		}
		ok, err := w.allowed(ctx, u)
		if err != nil {
			return out, err
		}
		if !ok {
			return out, fmt.Errorf("%s bu sayfayı otomatik okumaya kapatmış (robots.txt)", u.Host)
		}
		body, code, err := w.get(ctx, page)
		if err != nil {
			return out, fmt.Errorf("%s: %w", u.Host, err)
		}
		switch code {
		case http.StatusOK:
		case http.StatusForbidden, http.StatusTooManyRequests, http.StatusUnauthorized:
			return out, fmt.Errorf("%s isteği geri çevirdi (HTTP %d)", u.Host, code)
		default:
			return out, fmt.Errorf("%s: HTTP %d · %s", u.Host, code, u.Path)
		}
		out = merge(out, Read(body))
	}
	if f.CostPage != "" && wait(ctx, pause) {
		out.Lacks = w.costs(ctx, f)
	}
	return out, ctx.Err()
}

// costs is what f's commission page has stopped saying. A page that does not
// answer today says nothing either way; one that is gone says none of it.
func (w *Watcher) costs(ctx context.Context, f prop.Firm) []string {
	u, err := url.Parse(f.CostPage)
	if err != nil {
		return nil
	}
	if ok, err := w.allowed(ctx, u); err != nil || !ok {
		return nil
	}
	body, code, err := w.get(ctx, f.CostPage)
	switch {
	case err != nil:
		return nil
	case code == http.StatusOK:
		return lacks(body, f.CostSays)
	case code == http.StatusNotFound || code == http.StatusGone:
		return f.CostSays
	}
	return nil
}

func (w *Watcher) get(ctx context.Context, page string) (string, int, error) {
	hc := w.hc
	if w.Mirror != "" {
		hc = &http.Client{Timeout: 10 * time.Second} // the test's own machine
		page = w.Mirror + "/" + strings.TrimPrefix(strings.TrimPrefix(page, "https://"), "http://")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; "+agent+"/1.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	req.Header.Set("Accept-Language", "en")
	resp, err := hc.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPage))
	return string(body), resp.StatusCode, err
}

/* ── the administrator's side ───────────────────────────────────────────── */

// States of a firm.
const (
	Same    = "same"    // its pages say what we do
	Changed = "changed" // they do not any more
	Failing = "failing" // they have not been readable for days
	Due     = "due"     // a number no program can read is due an eye
	Manual  = "manual"  // such numbers, looked at lately
	Unread  = "unread"  // not read yet
)

// Status is one firm as the administrator sees it.
type Status struct {
	Firm      string    `json:"firm"`
	State     string    `json:"state"`
	Pages     []string  `json:"pages"`
	CostPage  string    `json:"costPage,omitempty"`
	Manual    string    `json:"manual,omitempty"`
	Confirmed time.Time `json:"confirmed,omitzero"`
	Checked   time.Time `json:"checked,omitzero"`
	Failing   time.Time `json:"failing,omitzero"`
	Err       string    `json:"error,omitempty"`
	Report    Report    `json:"report"`
	Programs  []Program `json:"programs"`
	// Facts is what is known of the firm, kind by kind.
	Facts []Fact `json:"facts"`
}

// Fact is one of them with what the administrator found looking at it by hand, nil for
// one not looked at since it has this value.
type Fact struct {
	prop.Fact
	Mark *Mark `json:"mark,omitempty"`
}

// Mark says a value was looked at by hand: it is right, or Note is.
type Mark struct {
	Note string    `json:"note,omitempty"`
	At   time.Time `json:"at"`
}

// Program is a programme on offer, and whether it is the administrator's
// correction of the built-in one.
type Program struct {
	prop.Preset
	Edited bool `json:"edited,omitempty"`
}

// List is every firm, and whether they are being read right now.
func (w *Watcher) List() (firms []Status, running bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	list, now := w.presets(), w.now().UTC()
	for _, f := range prop.Firms() {
		s := w.status(f, list, now)
		for _, p := range list {
			if p.Firm == f.Name {
				e, ok := w.edits[key(p.Firm, p.Program)]
				s.Programs = append(s.Programs, Program{p, ok && e.Read == p.Read})
			}
		}
		s.Facts = w.facts(list, f.Name)
		firms = append(firms, s)
	}
	return firms, w.running
}

// facts is what is known of a firm, with the marks that are on it as it is now. w.mu is
// held.
func (w *Watcher) facts(list []prop.Preset, firm string) []Fact {
	own := slices.DeleteFunc(slices.Clone(list), func(p prop.Preset) bool { return p.Firm != firm })
	var out []Fact
	for _, f := range prop.Facts(own) {
		fact := Fact{Fact: f}
		if m, ok := w.marks[key(firm, f.Kind)]; ok && m.Seen == f.Print {
			fact.Mark = &Mark{m.Note, m.Marked}
		}
		out = append(out, fact)
	}
	return out
}

// ErrStale says the value has changed since the page that asks was drawn.
var ErrStale = errors.New("bu bilgi sen bakarken değişti; paneli kapatıp yeniden aç")

// maxNote bounds what is written beside a value, in characters.
const maxNote = 500

// Mark keeps what the administrator found looking at a firm's value by hand: with no
// note it is right, or is not to be found by them either. seen is the value's print.
func (w *Watcher) Mark(firm, kind, seen, note string) (Mark, error) {
	if _, err := find(firm); err != nil {
		return Mark{}, err
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxNote {
		return Mark{}, fmt.Errorf("not en çok %d karakter olabilir", maxNote)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	facts := w.facts(w.presets(), firm)
	i := slices.IndexFunc(facts, func(f Fact) bool { return f.Kind == kind })
	if i < 0 {
		return Mark{}, fmt.Errorf("bilgi bulunamadı: %s %s", firm, kind)
	}
	if facts[i].Print != seen {
		return Mark{}, ErrStale
	}
	m := store.PropMark{Firm: firm, Kind: kind, Seen: seen, Note: note, Marked: w.now().UTC().Truncate(time.Millisecond)}
	if err := w.store.SavePropMark(m); err != nil {
		return Mark{}, err
	}
	w.marks[key(firm, kind)] = m
	return Mark{m.Note, m.Marked}, nil
}

// looked is when a firm's rules and fees were last both found right by hand, zero where
// they were not since they are as they are. w.mu is held.
func (w *Watcher) looked(list []prop.Preset, firm string) time.Time {
	var at time.Time
	if w.marks[key(firm, "rules")].Seen == "" || w.marks[key(firm, "fees")].Seen == "" {
		return at
	}
	for _, f := range w.facts(list, firm)[:2] {
		if f.Mark == nil || f.Mark.Note != "" {
			return time.Time{}
		}
		if at.IsZero() || f.Mark.At.Before(at) {
			at = f.Mark.At
		}
	}
	return at
}

// Unmark takes a mark back.
func (w *Watcher) Unmark(firm, kind string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.store.DeletePropMark(firm, kind); err != nil {
		return err
	}
	delete(w.marks, key(firm, kind))
	return nil
}

func (w *Watcher) status(f prop.Firm, list []prop.Preset, now time.Time) Status {
	st := w.firms[f.Name]
	s := Status{Firm: f.Name, State: Same, Pages: f.Pages, CostPage: f.CostPage, Manual: f.Manual,
		Confirmed: st.Confirmed, Checked: st.Checked, Failing: st.Failing, Err: st.Err}
	for _, day := range []time.Time{readOn(prop.Presets(), f.Name), w.looked(list, f.Name)} {
		if day.After(s.Confirmed) {
			s.Confirmed = day
		}
	}
	due := now.Sub(s.Confirmed) > confirmEvery
	if f.Manual == "" && !st.Checked.IsZero() {
		s.Report = report(st, fees(list, f.Name))
	}
	byHand := f.Manual != "" || len(s.Report.Unread) > 0
	switch {
	case s.Report.Changed():
		s.State = Changed
	case f.Manual == "" && !st.Failing.IsZero() && now.Sub(st.Failing) > failingAfter:
		s.State = Failing
	case byHand && due:
		s.State = Due
	case byHand:
		s.State = Manual
	case st.Checked.IsZero():
		s.State = Unread
	}
	return s
}

// Confirm says the numbers were held to the pages by hand and are right. What
// the pages say now becomes the baseline.
func (w *Watcher) Confirm(ctx context.Context, firm string) error {
	f, err := find(firm)
	if err != nil {
		return err
	}
	w.reading.Lock()
	defer w.reading.Unlock()
	var d Digest
	var readErr error
	if f.Manual == "" {
		d, readErr = w.read(ctx, f, w.Pause/5)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now().UTC()
	st := w.firms[f.Name]
	st.Firm, st.Confirmed, st.Told = f.Name, now, time.Time{}
	switch {
	case f.Manual != "":
	case readErr == nil && !d.empty():
		st.Seen, st.Tried, st.Checked, st.Failing, st.Err = encode(d), now, now, time.Time{}, ""
		st.Baseline = st.Seen
	case st.Seen != "": // the last good reading is what was looked at
		st.Baseline = st.Seen
	}
	return w.save(st)
}

// Correct offers p's numbers in place of the programme's own, read today.
func (w *Watcher) Correct(p prop.Preset) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, own := range prop.Presets() {
		if own.Firm != p.Firm || own.Program != p.Program {
			continue
		}
		// The firm, its page and its currency are the program's business.
		p.Rules.ID, p.Rules.Name, p.Rules.Phase = 0, "", ""
		p.Rules.Firm, p.Rules.Program, p.Rules.Currency = own.Rules.Firm, own.Rules.Program, own.Rules.Currency
		own.Rules, own.Phases, own.Sizes, own.Read = p.Rules, p.Phases, p.Sizes, w.now().UTC().Format(time.DateOnly)
		slices.SortFunc(own.Sizes, func(a, b prop.Size) int { return int(a.InitialBalance - b.InitialBalance) })
		if err := own.Validate(); err != nil {
			return err
		}
		data, err := json.Marshal(own)
		if err != nil {
			return err
		}
		if err := w.store.SavePropProgram(store.PropProgram{Firm: own.Firm, Program: own.Program, Data: string(data), Updated: w.now().UTC()}); err != nil {
			return err
		}
		before := fees(w.presets(), own.Firm)
		w.edits[key(own.Firm, own.Program)] = own
		return w.absorb(own.Firm, before)
	}
	return fmt.Errorf("program bulunamadı: %s %s", p.Firm, p.Program)
}

// absorb takes the fees a correction brought into the baseline, where the
// pages showed them: a fee put right is no longer a price new to the page.
// Whatever else changed there still waits for an eye. w.mu is held.
func (w *Watcher) absorb(firm string, before []float64) error {
	st, ok := w.firms[firm]
	if !ok || st.Baseline == "" {
		return nil
	}
	base, seen := decode(st.Baseline), decode(st.Seen)
	now := fees(w.presets(), firm)
	for _, place := range learn(before, base.Prices) {
		for _, fee := range now {
			if slices.Contains(seen.Prices[place], fee) && !slices.Contains(base.Prices[place], fee) {
				base.Prices[place] = append(base.Prices[place], fee)
				slices.Sort(base.Prices[place])
			}
		}
	}
	st.Baseline = encode(base)
	if !report(st, now).Changed() {
		st.Told = time.Time{}
	}
	return w.save(st)
}

// Restore takes a correction back.
func (w *Watcher) Restore(firm, program string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.store.DeletePropProgram(firm, program); err != nil {
		return err
	}
	delete(w.edits, key(firm, program))
	return nil
}

// Health is the watch's line on the Sistem page.
func (w *Watcher) Health(now time.Time) health.Check {
	w.mu.Lock()
	defer w.mu.Unlock()
	c := health.Check{Key: HealthKey, Group: health.GroupData, Name: "Prop firma kuralları", State: health.OK}
	list := w.presets()
	names := map[string][]string{}
	var last time.Time
	for _, f := range prop.Firms() {
		s := w.status(f, list, now)
		names[s.State] = append(names[s.State], f.Name)
		if t := w.firms[f.Name].Tried; t.After(last) {
			last = t
		}
		if s.Checked.After(c.LastOK) {
			c.LastOK = s.Checked
		}
	}
	var say []string
	part := func(state, what string) {
		if n := names[state]; len(n) > 3 {
			say = append(say, fmt.Sprintf("%d firma %s", len(n), what))
		} else if len(n) > 0 {
			say = append(say, strings.Join(n, ", ")+" "+what)
		}
	}
	part(Changed, "değişti")
	part(Failing, "okunamıyor")
	part(Due, "elle bakılacak")
	attention := len(say)
	if n := len(names[Same]); n > 0 {
		say = append(say, fmt.Sprintf("%d firma aynı", n))
	}
	if n := len(names[Unread]); n > 0 {
		say = append(say, fmt.Sprintf("%d firma henüz okunamadı", n))
	}
	if n := len(names[Manual]); n > 0 {
		say = append(say, fmt.Sprintf("%d firma elle izleniyor", n))
	}
	c.Detail = strings.Join(say, " · ")
	switch {
	case last.IsZero():
		c.State, c.Detail = health.Unknown, "ilk okuma birkaç dakika içinde"
	case now.Sub(last) > failingAfter:
		c.State, c.Err = health.Fail, "sayfalar "+health.Ago(now.Sub(last))+" önce okundu, sonrası yok"
	case len(names[Failing]) > 0 && len(names[Same])+len(names[Changed]) == 0:
		c.State, c.Err = health.Fail, "hiçbir firmanın sayfası okunamıyor"
	case attention > 0:
		c.State = health.Warn
	}
	return c
}

// HealthKey is the line's key on the Sistem page.
const HealthKey = "prop-rules"
