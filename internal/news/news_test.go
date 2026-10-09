package news

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestParseTimeHandlesEveryConfiguredFeedsStamp uses timestamps copied from the
// live feeds, because the formats a publisher actually emits are the only ones
// that matter and they are not what the specification promises.
func TestParseTimeHandlesEveryConfiguredFeedsStamp(t *testing.T) {
	for _, tc := range []struct {
		src, stamp string
		wantUTC    string
	}{
		{"Foreks", "Tue, 18 Aug 2026 12:03:19 +0000", "2026-08-18T12:03:19Z"},
		{"AA Ekonomi", "Tue, 18 Aug 2026 14:25:45 +0300", "2026-08-18T11:25:45Z"},
		{"Fed FOMC", "Wed, 29 Jul 2026 18:00:00 GMT", "2026-07-29T18:00:00Z"},
		{"Fed konuşma", "Wed, 5 Aug 2026 20:05:00 GMT", "2026-08-05T20:05:00Z"},
		{"ECB", "Mon, 17 Aug 2026 11:30:00 +0200", "2026-08-17T09:30:00Z"},
		{"BoJ", "Mon, 17 Aug 2026 17:00:00 +0900", "2026-08-17T08:00:00Z"},
		{"Census", "Fri, 14 Aug 2026 10:00:00 -0400", "2026-08-14T14:00:00Z"},
		{"ForexLive", "Tue, 18 Aug 2026 11:22:35 GMT", "2026-08-18T11:22:35Z"},
		// EIA stamps an abbreviation and pads with a second space.
		{"EIA", "Mon, 17 Aug 2026  09:00:00 EST", "2026-08-17T14:00:00Z"},
		{"EIA basın", "Tue, 11 Aug 2026 12:00:00 EST", "2026-08-11T17:00:00Z"},
	} {
		t.Run(tc.src, func(t *testing.T) {
			got := parseTime(tc.stamp)
			if got.IsZero() {
				t.Fatalf("%q çözülemedi", tc.stamp)
			}
			if s := got.UTC().Format(time.RFC3339); s != tc.wantUTC {
				t.Fatalf("%q -> %s, beklenen %s", tc.stamp, s, tc.wantUTC)
			}
		})
	}
}

// TestParseTimeKeepsUTCZonesAtZeroOffset guards the rewrite from overreaching:
// GMT and UTC already resolve correctly and must not be shifted.
func TestParseTimeKeepsUTCZonesAtZeroOffset(t *testing.T) {
	for _, s := range []string{
		"Tue, 18 Aug 2026 11:22:35 GMT",
		"Tue, 18 Aug 2026 11:22:35 UTC",
	} {
		got := parseTime(s)
		if got.IsZero() {
			t.Fatalf("%q çözülemedi", s)
		}
		if _, off := got.Zone(); off != 0 {
			t.Fatalf("%q offset %d aldı, 0 olmalı", s, off)
		}
	}
}

func TestParseTimeRejectsGarbage(t *testing.T) {
	for _, s := range []string{"", "   ", "dün", "17/08/2026 yaklaşık"} {
		if got := parseTime(s); !got.IsZero() {
			t.Fatalf("%q sıfır olmayan zaman üretti: %v", s, got)
		}
	}
}

func TestDefaultSourcesAreWellFormed(t *testing.T) {
	seenName := map[string]bool{}
	seenURL := map[string]bool{}
	byTier := map[string]int{}

	for _, s := range DefaultSources() {
		if s.Name == "" {
			t.Fatalf("isimsiz kaynak: %+v", s)
		}
		if seenName[s.Name] {
			t.Fatalf("mükerrer isim: %q", s.Name)
		}
		seenName[s.Name] = true

		if seenURL[s.URL] {
			t.Fatalf("mükerrer URL: %q", s.URL)
		}
		seenURL[s.URL] = true

		u, err := url.Parse(s.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			t.Fatalf("%s: kullanılamaz URL %q", s.Name, s.URL)
		}
		if _, ok := TierOrder[s.Tier]; !ok {
			t.Fatalf("%s: bilinmeyen katman %q", s.Name, s.Tier)
		}
		switch s.Category {
		case "kripto", "forex", "makro", "emtia":
		default:
			t.Fatalf("%s: bilinmeyen kategori %q", s.Name, s.Category)
		}
		byTier[s.Tier]++
	}

	// Every tier must actually be populated; an empty one means the panel would
	// render a heading over nothing.
	for tier := range TierOrder {
		if byTier[tier] == 0 {
			t.Fatalf("%q katmanında hiç kaynak yok", tier)
		}
	}
}

// TestNoNewspaperEconomyDesks records a decision that measurement drove: those
// feeds carry mostly SEO filler and general politics, so they are excluded on
// purpose rather than overlooked.
func TestNoNewspaperEconomyDesks(t *testing.T) {
	banned := []string{
		"hurriyet.com.tr", "sabah.com.tr", "milliyet.com.tr", "cnnturk.com",
		"haberturk.com", "ntv.com.tr", "bigpara.hurriyet.com.tr",
	}
	for _, s := range DefaultSources() {
		for _, b := range banned {
			if strings.Contains(s.URL, b) {
				t.Fatalf("gazete ekonomi servisi geri eklenmiş: %s (%s)", s.Name, s.URL)
			}
		}
	}
}

// TestParseReadsRSSAndAtom checks both feed shapes land in the same struct.
func TestParseReadsRSSAndAtom(t *testing.T) {
	rss := `<rss><channel><item>
	  <title>Fed faizi sabit tuttu</title>
	  <link>https://example.org/a</link>
	  <pubDate>Tue, 18 Aug 2026 12:03:19 +0000</pubDate>
	  <description>&lt;p&gt;Komite &lt;b&gt;politika&lt;/b&gt; faizini değiştirmedi.&lt;/p&gt;</description>
	</item></channel></rss>`

	items, err := parse([]byte(rss), "Test", "https://example.com/rss")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("1 kayıt bekleniyordu, %d geldi", len(items))
	}
	it := items[0]
	if it.Title != "Fed faizi sabit tuttu" {
		t.Fatalf("başlık: %q", it.Title)
	}
	if it.URL != "https://example.org/a" {
		t.Fatalf("link: %q", it.URL)
	}
	if it.Published.IsZero() {
		t.Fatal("tarih çözülemedi")
	}
	if strings.Contains(it.Summary, "<") {
		t.Fatalf("HTML etiketleri temizlenmemiş: %q", it.Summary)
	}
}

// TestParseTelegramReadsChannelPreview uses a trimmed excerpt of the real
// markup t.me/s/<channel> serves (fetched and inspected by hand), including a
// media-only post with no text div, which must be skipped rather than crash
// the alignment between text and metadata.
func TestParseTelegramReadsChannelPreview(t *testing.T) {
	page := `<div class="tgme_widget_message_wrap js-widget_message_wrap"><div class="tgme_widget_message text_not_supported_wrap js-widget_message" data-post="x/1">
<div class="tgme_widget_message_bubble">
<div class="tgme_widget_message_text js-message_text" dir="auto"><i class="emoji"><b>🔥</b></i> ABD Borsaları açıldı       <br/>       <br/>Dow Jones: +0.26%<br/>S&amp;P 500: +0.28%<br/><br/>Bazzi Market News</div>
<div class="tgme_widget_message_footer compact js-message_footer">
  <div class="tgme_widget_message_info short js-message_info">
    <span class="tgme_widget_message_views">82</span><span class="tgme_widget_message_meta"><a class="tgme_widget_message_date" href="https://t.me/bazzicryptotoplulugu/5274"><time datetime="2026-08-13T13:31:51+00:00" class="time">13:31</time></a></span>
  </div>
</div>
</div></div></div><div class="tgme_widget_message_wrap js-widget_message_wrap"><div class="tgme_widget_message text_not_supported_wrap js-widget_message" data-post="x/2">
<div class="tgme_widget_message_bubble">
<div class="tgme_widget_message_footer compact js-message_footer">
  <div class="tgme_widget_message_info short js-message_info">
    <span class="tgme_widget_message_meta"><a class="tgme_widget_message_date" href="https://t.me/bazzicryptotoplulugu/5275"><time datetime="2026-08-13T13:40:00+00:00" class="time">13:40</time></a></span>
  </div>
</div>
</div></div></div>`

	items, err := parseTelegram([]byte(page), "Test Kanalı", "https://t.me/s/test")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("medya-only gönderi atlanmalıydı, %d kayıt geldi", len(items))
	}
	it := items[0]
	if it.URL != "https://t.me/bazzicryptotoplulugu/5274" {
		t.Fatalf("link: %q", it.URL)
	}
	if !strings.Contains(it.Title, "ABD Borsaları açıldı") {
		t.Fatalf("başlık: %q", it.Title)
	}
	if strings.Contains(it.Summary, "<") {
		t.Fatalf("HTML etiketleri temizlenmemiş: %q", it.Summary)
	}
	if !strings.Contains(it.Summary, "Dow Jones: +0.26%") {
		t.Fatalf("özet br/entity dönüşümünü kaybetmiş: %q", it.Summary)
	}
	wantTime := time.Date(2026, 8, 13, 13, 31, 51, 0, time.UTC)
	if !it.Published.Equal(wantTime) {
		t.Fatalf("tarih: %v, beklenen %v", it.Published, wantTime)
	}
}

// TestInstrumentsAreWellFormed catches the two mistakes hand-editing a list
// this size invites: the same symbol listed twice under different keywords
// (a typo'd copy-paste), and the same keyword pointing at two different
// symbols (whichever comes first in the slice would silently win and the
// other instrument could never be detected).
func TestInstrumentsAreWellFormed(t *testing.T) {
	seenSymbol := map[string]bool{}
	seenWord := map[string]string{} // word -> symbol that claimed it
	for _, in := range instruments {
		if in.symbol == "" {
			t.Fatalf("sembolsüz kayıt: %+v", in)
		}
		if seenSymbol[in.symbol] {
			t.Fatalf("mükerrer sembol: %q", in.symbol)
		}
		seenSymbol[in.symbol] = true

		if len(in.words) == 0 {
			t.Fatalf("%s: hiç anahtar kelime yok", in.symbol)
		}
		for _, w := range in.words {
			if w == "" {
				t.Fatalf("%s: boş anahtar kelime", in.symbol)
			}
			if w != strings.ToLower(w) {
				t.Fatalf("%s: anahtar kelime küçük harfle yazılmalı: %q", in.symbol, w)
			}
			if owner, ok := seenWord[w]; ok {
				t.Fatalf("%q kelimesi hem %s hem %s için kullanılmış", w, owner, in.symbol)
			}
			seenWord[w] = in.symbol
		}
	}
}

// TestDetectSymbolsDoesNotCollideOnCommonFinanceWords is a regression guard
// for the exact failure mode the instruments list is hand-curated to avoid:
// a keyword that is also ordinary trading-desk vocabulary tagging every
// headline that uses it, unrelated to the instrument.
func TestDetectSymbolsDoesNotCollideOnCommonFinanceWords(t *testing.T) {
	headlines := []string{
		"Analysts raise their price target after strong earnings",
		"Fed sparks fresh optimism across markets",
		"Order flow turns bearish into the close",
		"Yield curve steepens as rate cut bets grow",
		"Quant funds pile into momentum trades",
		"Traders arb the spread between the two contracts",
		"Markets open at 09:00 GMT",
		"Stocks dash higher into the close",
		"The company guided compound growth of 12%",
		"Trump announces new tariffs on steel imports",
	}
	for _, h := range headlines {
		if got := detectSymbols(h); len(got) != 0 {
			t.Fatalf("%q yanlışlıkla eşleşti: %v", h, got)
		}
	}
}

// Two feeds given the same name must still produce different ids for items with
// the same key; the name is whatever an account typed.
func TestIDFollowsTheFeedAddressNotItsName(t *testing.T) {
	const rss = `<rss><channel><item><title>Başlık</title><guid>g-1</guid><link>https://x.example/1</link></item></channel></rss>`
	real, err := parse([]byte(rss), "Reuters", "https://real.example/rss")
	if err != nil || len(real) != 1 {
		t.Fatalf("%v %+v", err, real)
	}
	fake, err := parse([]byte(rss), "Reuters", "https://fake.example/rss")
	if err != nil || len(fake) != 1 {
		t.Fatalf("%v %+v", err, fake)
	}
	if real[0].ID == fake[0].ID {
		t.Fatal("aynı adlı iki farklı feed aynı kimliği üretti")
	}
	if real[0].Feed != "https://real.example/rss" {
		t.Fatalf("feed adresi taşınmadı: %q", real[0].Feed)
	}
	renamed, _ := parse([]byte(rss), "Başka ad", "https://real.example/rss")
	if renamed[0].ID != real[0].ID {
		t.Fatal("kaynağın adını değiştirmek kimliği değiştirmemeli")
	}
}
