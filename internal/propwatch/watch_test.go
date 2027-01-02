package propwatch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"trader/internal/health"
	"trader/internal/prop"
	"trader/internal/store"
)

// site plays every firm's site: its pages carry the fees on offer and a rule,
// until a test changes them.
type site struct {
	mu    sync.Mutex
	fees  map[string]string // a figure on the pages → what stands there instead
	rule  string
	code  int
	asked []string
	// commission is a figure the firms' commission pages have changed, costs
	// what those pages answer instead of themselves.
	commission string
	costs      int
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, r.URL.RequestURI())
	if strings.HasSuffix(r.URL.Path, "/robots.txt") {
		http.NotFound(w, r)
		return
	}
	if s.code != 0 {
		w.WriteHeader(s.code)
		return
	}
	page := "https:/" + r.URL.RequestURI()
	var b strings.Builder
	for _, f := range prop.Firms() {
		if f.CostPage == page {
			if s.costs != 0 {
				w.WriteHeader(s.costs)
				return
			}
			for _, line := range f.CostSays {
				fmt.Fprintf(&b, "<p>%s</p>", strings.ReplaceAll(line, s.commission, "$1"))
			}
		}
		if !slices.Contains(f.Pages, page) {
			continue
		}
		for _, fee := range fees(prop.Presets(), f.Name) {
			v := fmt.Sprintf("%g", fee)
			if now, ok := s.fees[v]; ok {
				v = now
			}
			fmt.Fprintf(&b, `<script>{"price":%s}</script>`, v)
		}
	}
	fmt.Fprintf(&b, "<p>Maximum Daily Loss</p><p>%s</p><p>Max Loss</p><p>10%%</p><p>Consistency</p><p>None</p>", s.rule)
	_, _ = w.Write([]byte(b.String()))
}

func (s *site) set(f func(*site)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s)
}

type rig struct {
	*Watcher
	site  *site
	store *store.Store
	clock time.Time
	told  []string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	r := &rig{site: &site{rule: "5%", fees: map[string]string{}, commission: "none yet"}, store: st, clock: dayAfterReading()}
	srv := httptest.NewServer(r.site)
	t.Cleanup(srv.Close)
	r.start(t, srv.URL)
	return r
}

// dayAfterReading is the morning after the last of the built-in numbers was read: what
// happens then is newer than all of them, as it is on a server.
func dayAfterReading() time.Time {
	var last time.Time
	for _, f := range prop.Firms() {
		if read := readOn(prop.Presets(), f.Name); read.After(last) {
			last = read
		}
	}
	return last.Add(30 * time.Hour)
}

func (r *rig) start(t *testing.T, mirror string) {
	w, err := New(r.store)
	if err != nil {
		t.Fatal(err)
	}
	w.now, w.Pause, w.Mirror = func() time.Time { return r.clock }, 0, mirror
	w.Notify = func(s string) { r.told = append(r.told, s) }
	r.Watcher = w
}

func (r *rig) state(t *testing.T, firm string) Status {
	t.Helper()
	list, _ := r.List()
	for _, s := range list {
		if s.Firm == firm {
			return s
		}
	}
	t.Fatalf("listede yok: %s", firm)
	return Status{}
}

func (r *rig) offer(t *testing.T, firm, program string) prop.Preset {
	t.Helper()
	for _, p := range r.Presets() {
		if p.Firm == firm && p.Program == program {
			return p
		}
	}
	t.Fatalf("program yok: %s %s", firm, program)
	return prop.Preset{}
}

// day lets a day pass and has the pages read.
func (r *rig) day() {
	r.clock = r.clock.Add(25 * time.Hour)
	r.CheckAll(context.Background(), readEvery)
}

func TestAChangedFeeIsFoundToldOnceAndPutRight(t *testing.T) {
	r := newRig(t)
	if c := r.Health(r.clock); c.State != health.Unknown {
		t.Fatalf("okunmadan önce: %+v", c)
	}
	r.CheckAll(context.Background(), readEvery)
	if c := r.Health(r.clock); c.State != health.OK || !strings.Contains(c.Detail, "firma aynı") {
		t.Fatalf("ilk okuma: %+v", c)
	}
	if p := r.offer(t, "FTMO", "2-Step"); p.Changed || p.Checked != r.clock.Format(time.DateOnly) {
		t.Fatalf("aynı kalan program: değişti %v, bakıldı %q", p.Changed, p.Checked)
	}

	r.site.set(func(s *site) { s.fees["549.99"] = "529.99" }) // FundedNext Stellar 2-Step 100K
	r.day()
	s := r.state(t, "FundedNext")
	if s.State != Changed || len(s.Report.Gone) != 1 || s.Report.Gone[0].Fee != 549.99 || s.Report.Gone[0].Near[0] != 529.99 {
		t.Fatalf("ücret değişikliği: %+v", s.Report)
	}
	if len(r.told) != 1 || !strings.Contains(r.told[0], "FundedNext: Stellar 2-Step 100K ücreti 549.99 → 529.99") {
		t.Fatalf("haber: %q", r.told)
	}
	if c := r.Health(r.clock); c.State != health.Warn || !strings.HasPrefix(c.Detail, "FundedNext değişti") {
		t.Fatalf("Sistem satırı: %+v", c)
	}
	if !r.offer(t, "FundedNext", "Stellar Lite").Changed || r.offer(t, "FTMO", "2-Step").Changed {
		t.Fatal("formdaki uyarı yanlış firmada")
	}
	r.day()
	if len(r.told) != 1 {
		t.Fatalf("aynı değişiklik ikinci kez söylendi: %q", r.told)
	}

	// The administrator takes the new fee: the panel offers it at once, and
	// there is nothing left to look at.
	p := r.offer(t, "FundedNext", "Stellar 2-Step")
	i := slices.IndexFunc(p.Sizes, func(s prop.Size) bool { return s.InitialBalance == 100000 })
	p.Sizes[i].Fee = 529.99
	if err := r.Correct(p); err != nil {
		t.Fatal(err)
	}
	if s := r.state(t, "FundedNext"); s.State != Same || s.Report.Changed() {
		t.Fatalf("düzeltmeden sonra: %s %+v", s.State, s.Report)
	}
	if got := r.offer(t, "FundedNext", "Stellar 2-Step"); got.Sizes[i].Fee != 529.99 || got.Read != r.clock.Format(time.DateOnly) {
		t.Fatalf("yeni ücret sunulmuyor: %+v %s", got.Sizes[i], got.Read)
	}

	// Kept over a restart, and taken back.
	r.start(t, r.Mirror)
	if got := r.offer(t, "FundedNext", "Stellar 2-Step"); got.Sizes[i].Fee != 529.99 {
		t.Fatal("düzeltme yeniden başlatınca kayboldu")
	}
	if err := r.Restore("FundedNext", "Stellar 2-Step"); err != nil {
		t.Fatal(err)
	}
	if got := r.offer(t, "FundedNext", "Stellar 2-Step"); got.Sizes[i].Fee != 549.99 {
		t.Fatal("ilk haline dönmedi")
	}
}

// The commission is held to the page that states it, and to nothing else about
// that page: one that will not answer today is no news.
func TestAChangedCommissionIsFound(t *testing.T) {
	r := newRig(t)
	r.CheckAll(context.Background(), readEvery)
	if s := r.state(t, "Funded Trader Markets"); s.State != Same || s.CostPage == "" {
		t.Fatalf("ilk okuma: %+v", s)
	}
	r.site.set(func(s *site) { s.costs = http.StatusTooManyRequests })
	r.day()
	if s := r.state(t, "Funded Trader Markets"); s.State != Same {
		t.Fatalf("cevap vermeyen komisyon sayfası: %+v", s.Report)
	}
	r.site.set(func(s *site) { s.costs, s.commission = 0, "$7" })
	r.day()
	s := r.state(t, "Funded Trader Markets")
	if s.State != Changed || !slices.Equal(s.Report.Costs, []string{"$7 per lot (round turn)"}) || len(s.Report.Gone) != 0 {
		t.Fatalf("komisyon değişikliği: %+v", s.Report)
	}
	if !slices.ContainsFunc(r.told, func(s string) bool { return strings.Contains(s, "Funded Trader Markets: komisyon") }) {
		t.Fatalf("haber: %q", r.told)
	}
	if s := r.state(t, "BEM Funding"); s.State != Same {
		t.Fatalf("başka firma: %+v", s.Report)
	}
	if err := r.Confirm(context.Background(), "Funded Trader Markets"); err != nil {
		t.Fatal(err)
	}
	if s := r.state(t, "Funded Trader Markets"); s.State != Same {
		t.Fatalf("onaydan sonra: %+v", s.Report)
	}
}

func TestACorrectionLeavesOtherChangesWaiting(t *testing.T) {
	r := newRig(t)
	r.CheckAll(context.Background(), readEvery)
	r.site.set(func(s *site) { s.fees["540"], s.rule = "520", "4%" })
	r.day()
	p := r.offer(t, "FTMO", "2-Step")
	i := slices.IndexFunc(p.Sizes, func(s prop.Size) bool { return s.Fee == 540 })
	p.Sizes[i].Fee = 520
	if err := r.Correct(p); err != nil {
		t.Fatal(err)
	}
	s := r.state(t, "FTMO")
	if s.State != Changed || len(s.Report.Gone) != 0 || !slices.Contains(s.Report.Added, "maximum daily loss: 4%") {
		t.Fatalf("kural değişikliği de kapandı: %+v", s.Report)
	}
	r.day() // the next reading does not settle it either
	if s = r.state(t, "FTMO"); s.State != Changed {
		t.Fatalf("bakılmadan kapandı: %+v", s)
	}
	if err := r.Confirm(context.Background(), "FTMO"); err != nil {
		t.Fatal(err)
	}
	if s = r.state(t, "FTMO"); s.State != Same || !s.Confirmed.Equal(r.clock) {
		t.Fatalf("onaydan sonra: %+v", s)
	}
}

func TestPagesThatRefuseAreNotChanges(t *testing.T) {
	r := newRig(t)
	r.CheckAll(context.Background(), readEvery)
	r.site.set(func(s *site) { s.code = http.StatusForbidden })
	r.day()
	s := r.state(t, "FTMO")
	if s.State != Same || !strings.Contains(s.Err, "geri çevirdi") {
		t.Fatalf("bir gün kapalı kalan site: %s %q", s.State, s.Err)
	}
	for range 3 {
		r.day()
	}
	if s = r.state(t, "FTMO"); s.State != Failing {
		t.Fatalf("dört gündür kapalı: %s", s.State)
	}
	if c := r.Health(r.clock); c.State != health.Fail {
		t.Fatalf("hiçbiri okunamıyor: %+v", c)
	}
	if len(r.told) != 0 {
		t.Fatalf("kapalı site değişiklik diye söylendi: %q", r.told)
	}
	r.site.set(func(s *site) { s.code = 0 })
	r.day()
	if s = r.state(t, "FTMO"); s.State != Same || s.Err != "" || !s.Failing.IsZero() {
		t.Fatalf("düzelen site: %+v", s)
	}
}

func TestABlockPageIsNotARuleChange(t *testing.T) {
	base := Digest{Prices: map[string][]float64{"price": {89, 250}}, Rules: []string{"a", "b", "c", "d"}}
	if !barred([]float64{89, 250}, base, Digest{}) {
		t.Error("boş sayfa içerik sayıldı")
	}
	if barred([]float64{89, 250}, base, Digest{Rules: []string{"a", "b", "c", "e"}}) {
		t.Error("kuralları duran sayfa engel sayıldı")
	}
	if barred([]float64{89, 250}, base, Digest{Prices: map[string][]float64{"price": {89}}}) {
		t.Error("ücreti duran sayfa engel sayıldı")
	}
}

func TestHandReadFirmsComeDueAfterAMonth(t *testing.T) {
	r := newRig(t)
	r.CheckAll(context.Background(), readEvery)
	if s := r.state(t, "Breakout"); s.State != Manual || s.Manual == "" {
		t.Fatalf("elle bakılan firma: %+v", s)
	}
	for _, u := range r.site.asked {
		if strings.Contains(u, "breakoutprop.com") || strings.Contains(u, "apextraderfunding.com") || strings.Contains(u, "fundingpips.com") {
			t.Fatalf("geri çeviren site yine de okundu: %s", u)
		}
	}
	r.clock = readOn(prop.Presets(), "Breakout").Add(33 * 24 * time.Hour)
	r.CheckAll(context.Background(), readEvery)
	if s := r.state(t, "Breakout"); s.State != Due {
		t.Fatalf("33 gün sonra: %s", s.State)
	}
	if c := r.Health(r.clock); c.State != health.Warn || !strings.Contains(c.Detail, "elle bakılacak") {
		t.Fatalf("Sistem satırı: %+v", c)
	}
	if err := r.Confirm(context.Background(), "Breakout"); err != nil {
		t.Fatal(err)
	}
	if s := r.state(t, "Breakout"); s.State != Manual {
		t.Fatalf("bakıldıktan sonra: %s", s.State)
	}
}

func TestCorrectRefusesWhatCannotBeOffered(t *testing.T) {
	r := newRig(t)
	p := r.offer(t, "Topstep", "Trading Combine")
	for name, spoil := range map[string]func(*prop.Preset){
		"olmayan program":   func(p *prop.Preset) { p.Program = "yok" },
		"boyutsuz":          func(p *prop.Preset) { p.Sizes = nil },
		"iki kez aynı":      func(p *prop.Preset) { p.Sizes = append(p.Sizes, p.Sizes[0]) },
		"yüzde 100 üstü":    func(p *prop.Preset) { p.Sizes[0].MaxLossPct = 120 },
		"adsız aşama":       func(p *prop.Preset) { p.Phases[0].Name = " " },
		"geçersiz tür":      func(p *prop.Preset) { p.Rules.MaxLossMode = "bozuk" },
		"olmayan saat dili": func(p *prop.Preset) { p.Rules.ResetZone = "Mars/Kuzey" },
	} {
		bad := p
		bad.Sizes, bad.Phases = slices.Clone(p.Sizes), slices.Clone(p.Phases)
		spoil(&bad)
		if err := r.Correct(bad); err == nil {
			t.Errorf("%s kabul edildi", name)
		}
	}
	// The firm, its page and its name stay the program's, and so does the account the
	// tests lead to where a correction leaves it out.
	p.Source, p.Rules.Firm, p.Rules.Name = "https://kotu.example", "Başka", "x"
	p.Phases = slices.DeleteFunc(slices.Clone(p.Phases), func(x prop.Phase) bool { return x.Name == prop.FundedPhase })
	if err := r.Correct(p); err != nil {
		t.Fatal(err)
	}
	if got := r.offer(t, "Topstep", "Trading Combine"); got.Source == "https://kotu.example" || got.Rules.Firm != "Topstep" || got.Rules.Name != "" ||
		len(got.Phases) != 2 || got.Phases[1].Name != prop.FundedPhase {
		t.Fatalf("düzeltme firmayı değiştirdi: %+v", got)
	}
}

// looked is one thing known of a firm as the administrator sees it.
func (r *rig) looked(t *testing.T, firm, kind string) Fact {
	t.Helper()
	for _, f := range r.state(t, firm).Facts {
		if f.Kind == kind {
			return f
		}
	}
	t.Fatalf("bilgi yok: %s %s", firm, kind)
	return Fact{}
}

func (r *rig) mark(t *testing.T, firm, kind, note string) {
	t.Helper()
	if _, err := r.Mark(firm, kind, r.looked(t, firm, kind).Print, note); err != nil {
		t.Fatal(err)
	}
}

// A mark made by hand is on the value that was looked at: it outlives a restart, and goes
// when the value does.
func TestAMarkLastsAsLongAsItsValue(t *testing.T) {
	r := newRig(t)
	r.mark(t, "FTMO", "fees", "")
	r.mark(t, "FTMO", "costs", " Lot başına 6 $ ")
	if f := r.looked(t, "FTMO", "fees"); f.Mark == nil || f.Mark.Note != "" || !f.Mark.At.Equal(r.clock) {
		t.Fatalf("işaret: %+v", f.Mark)
	}
	r.start(t, r.Mirror)
	if f := r.looked(t, "FTMO", "costs"); f.Mark == nil || f.Mark.Note != "Lot başına 6 $" {
		t.Fatalf("yeniden başlayınca: %+v", f.Mark)
	}
	p := r.offer(t, "FTMO", "2-Step")
	p.Sizes = slices.Clone(p.Sizes)
	p.Sizes[0].Fee++
	if err := r.Correct(p); err != nil {
		t.Fatal(err)
	}
	if r.looked(t, "FTMO", "fees").Mark != nil || r.looked(t, "FTMO", "costs").Mark == nil {
		t.Fatal("düzeltilen ücretin işareti durdu ya da komisyonunki gitti")
	}
	if err := r.Restore("FTMO", "2-Step"); err != nil {
		t.Fatal(err)
	}
	if r.looked(t, "FTMO", "fees").Mark == nil {
		t.Fatal("ilk haline dönen ücretin işareti dönmedi")
	}
	if err := r.Unmark("FTMO", "fees"); err != nil || r.looked(t, "FTMO", "fees").Mark != nil {
		t.Fatalf("geri alınan işaret: %v", err)
	}
}

// An hour the firm does not state is assumed until somebody puts one in.
func TestAnHourPutInByHandIsNotAssumed(t *testing.T) {
	r := newRig(t)
	if f := r.looked(t, "TradeDay", "reset"); f.State != prop.Missing {
		t.Fatalf("yazmadığı saat: %+v", f)
	}
	for _, own := range r.state(t, "TradeDay").Programs {
		p := own.Preset
		p.Rules.ResetHour = 18
		if err := r.Correct(p); err != nil {
			t.Fatal(err)
		}
	}
	if f := r.looked(t, "TradeDay", "reset"); f.State != prop.Found {
		t.Fatalf("elle yazılan saat: %+v", f)
	}
}

// Rules and fees marked right on the list are the monthly look at a firm no program reads.
func TestMarkingRulesAndFeesIsALook(t *testing.T) {
	r := newRig(t)
	r.clock = readOn(prop.Presets(), "Breakout").Add(33 * 24 * time.Hour)
	r.mark(t, "Breakout", "rules", "")
	if s := r.state(t, "Breakout"); s.State != Due {
		t.Fatalf("yalnız kurallara bakılınca: %s", s.State)
	}
	r.mark(t, "Breakout", "fees", "100K 500 $ olmuş")
	if s := r.state(t, "Breakout"); s.State != Due {
		t.Fatalf("ücreti yanlış bulununca: %s", s.State)
	}
	r.mark(t, "Breakout", "fees", "")
	if s := r.state(t, "Breakout"); s.State != Manual || !s.Confirmed.Equal(r.clock) {
		t.Fatalf("ikisine de bakılınca: %s %s", s.State, s.Confirmed)
	}
}
