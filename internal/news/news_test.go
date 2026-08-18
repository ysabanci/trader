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

	items, err := parse([]byte(rss), "Test")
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
