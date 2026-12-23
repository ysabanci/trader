package propwatch

import (
	"reflect"
	"slices"
	"testing"
)

// The ways the firms write a price, in small.
func TestReadFindsPricesHoweverTheyAreWritten(t *testing.T) {
	d := Read(
		`<li><span class="mr-2 w-20">$439.99</span><s>$549.99</s></li><p>€1,080 one time</p><p>345 €</p>`, // text
		`<script>self.__next_f.push([1,"{\"size\":\"100K\",\"originalPrice\":549.99,\"price\":\"$$439.99\"}"])</script>`,
		`<div data-config="{\u0022100000\u0022:{\u0022price\u0022:650,\u0022swap_free\u0022:320}}"></div>`,
		`<button data-lightning-price="99" data-label="$10K">`,
		`<div class="a">$</div><div class="b">248</div>`,
	)
	for place, want := range map[string][]float64{
		"originalPrice":        {549.99},
		"price":                {439.99, 650},
		"data-lightning-price": {99},
	} {
		if got := d.Prices[place]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, istenen %v", place, got, want)
		}
	}
	for _, v := range []float64{439.99, 549.99, 1080, 345, 248} {
		if !slices.Contains(d.Prices[written], v) {
			t.Errorf("yazıda %v okunmadı: %v", v, d.Prices[written])
		}
	}
	// A piece of a longer number is not a number: 1,080 holds no 80.
	for _, v := range []float64{80, 1, 39.99, 49.99} {
		if slices.Contains(d.Prices[written], v) {
			t.Errorf("%v başka bir sayının parçası", v)
		}
	}
}

func TestReadKeepsTheRuleLines(t *testing.T) {
	got := Read(`
		<tr><td>Maximum Daily Loss</td><td>5%</td><td>5%</td><td>4%</td><td>$19</td></tr>
		<tr><td>Minimum Trading Days</td><td>4 days</td></tr>
		<div>Consistency</div><div class="flex no-margin">None</div>
		<div>Max Loss</div><img width="1920" height="1080"><p>$13,207</p>
		<p>What is the daily loss limit?</p><p>253</p>
		<h3>Your drawdown no longer trails intraday</h3><b>1</b><b>2</b><b>$0 activation fee</b>
		<h3>Complete level 1 the moment you reach the profit target</h3><td>$5,000</td>
		<p>Once the best day passes 55% of the profit target, the profit target rises with it.</p>
		<script>{"consistencyEvalPct":50,"ref":"$L84"},{"profitTargetLabel":"x"}</script>`).Rules
	want := []string{
		"consistency: none",
		"maximum daily loss: 5% · 5% · 4%",
		"minimum trading days: 4 days",
		"once the best day passes 55% of the profit target, the profit target rises with it.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("kural satırları:\n%q\nistenen\n%q", got, want)
	}
}

func digest(place string, prices []float64, rules ...string) Digest {
	return Digest{Prices: map[string][]float64{place: prices, written: {7, 540, 12234}}, Rules: rules}
}

func TestCompare(t *testing.T) {
	ours := []float64{89, 250, 345, 540, 1080}
	base := digest("price", []float64{39, 89, 250, 345, 540, 1080}, "max daily loss: 5%", "max loss: 10%")

	if r := Compare(ours, base, base); r.Changed() || r.Unread != nil {
		t.Fatalf("aynı sayfa değişmiş sayıldı: %+v", r)
	}

	// A fee moved: the page's text still says 540 somewhere, the price field
	// does not, and what took its place is offered.
	now := digest("price", []float64{39, 89, 250, 345, 520, 1080}, "max daily loss: 5%", "max loss: 10%")
	r := Compare(ours, base, now)
	if len(r.Gone) != 1 || r.Gone[0].Fee != 540 || !reflect.DeepEqual(r.Gone[0].Near, []float64{520}) || r.New != nil {
		t.Fatalf("540 → 520 bulunmadı: %+v", r)
	}

	// Two programmes at one price, one of them moved: nothing of ours is gone,
	// and the new price says so.
	now = digest("price", []float64{39, 89, 250, 345, 510, 540, 1080}, "max daily loss: 5%", "max loss: 10%")
	if r = Compare(ours, base, now); r.Gone != nil || !reflect.DeepEqual(r.New, []float64{510}) {
		t.Fatalf("yeni fiyat bulunmadı: %+v", r)
	}

	// A rule.
	now = digest("price", base.Prices["price"], "max daily loss: 4%", "max loss: 10%")
	r = Compare(ours, base, now)
	if !reflect.DeepEqual(r.Added, []string{"max daily loss: 4%"}) || !reflect.DeepEqual(r.Removed, []string{"max daily loss: 5%"}) {
		t.Fatalf("kural değişikliği: %+v", r)
	}

	// The site was rebuilt and keeps the same prices under another name.
	now = Digest{Prices: map[string][]float64{"list_price": {89, 250, 345, 540, 1080}}, Rules: base.Rules}
	if r = Compare(ours, base, now); r.Changed() {
		t.Fatalf("yeri değişen aynı fiyatlar değişmiş sayıldı: %+v", r)
	}

	// Fees the page never showed are for an eye, and never raise an alarm.
	if r = Compare([]float64{57, 90}, digest("price", []float64{5}), digest("price", []float64{5})); r.Changed() || len(r.Unread) != 2 {
		t.Fatalf("sayfada olmayan ücretler: %+v", r)
	}
}

func TestRobots(t *testing.T) {
	r := robots{rules: parseRobots(`
User-agent: Googlebot
Disallow: /

User-agent: *
Disallow: /api/   # içerisi
Disallow: /*?add-to-cart=
Allow: /api/public
Disallow: /gizli$
`)}
	for path, want := range map[string]bool{
		"/": true, "/high-stakes/": true, "/api/x": false, "/api/public/y": true,
		"/plan?add-to-cart=3": false, "/gizli": false, "/gizli/olmayan": true,
	} {
		if got := r.allow(path); got != want {
			t.Errorf("%s: %v, istenen %v", path, got, want)
		}
	}
	// A group that names this program speaks instead of the one for everyone.
	r = robots{rules: parseRobots("User-agent: trader-terminal\nDisallow: /fiyat\n\nUser-agent: *\nDisallow: /\n")}
	if !r.allow("/kurallar") || r.allow("/fiyat") {
		t.Error("adıyla seslenen grup uygulanmadı")
	}
	if !(robots{}).allow("/her-yer") {
		t.Error("kuralsız site kapalı sayıldı")
	}
}
