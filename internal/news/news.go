// Package news collects headlines from public RSS and Atom feeds.
//
// Every item keeps its source and its own timestamp, because the point of
// reading several feeds at once is being able to see which one carried a story
// first and to cross-check it against the others.
package news

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"trader/internal/health"
	"trader/internal/store"
)

// Source is one feed the collector polls.
// Tier says what job a feed does, which matters more than how many feeds there
// are. A rate decision and a market recap are not the same kind of information
// and should not compete for the same row.
const (
	// TierPrimary is the institution publishing its own decision or data. It is
	// not reporting about an event, it is the event.
	TierPrimary = "birincil"
	// TierDesk is copy written for traders: levels, flows, session recaps.
	TierDesk = "masa"
	// TierWire is agency reporting — fast and factual, but secondhand.
	TierWire = "ajans"
	// TierCrypto is the crypto press, kept apart because its volume would
	// otherwise swamp everything else.
	TierCrypto = "kripto"
)

type Source struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Category string `json:"category"` // "kripto", "forex", "makro", "emtia"
	Tier     string `json:"tier"`
	Enabled  bool   `json:"enabled"`
	// Kind selects how the URL's response body is read. Empty (the zero value)
	// means RSS/Atom, the format every built-in source but Telegram uses.
	Kind string `json:"kind,omitempty"`
	// Turkish marks a feed whose headlines are in Turkish: it starts switched
	// off for somebody who reads the panel in English.
	Turkish bool `json:"-"`
}

// KindTelegram marks a Source whose URL is a public Telegram channel's web
// preview (t.me/s/<channel>) rather than a feed. That page has no API key, but
// it is server-rendered HTML, not XML, so it needs its own parser.
const KindTelegram = "telegram"

// DefaultSources are public, key-free feeds covering the markets this terminal
// watches. They are a starting point, not a fixed list: the panel can turn any
// of them off.
//
// Newspaper economy desks are deliberately absent. Sampling them showed the
// section is mostly search-engine filler and general politics — "Proforma
// Fatura Nedir", a Syria strike — so each one added noise without adding a
// headline the desk and agency feeds did not already carry.
func DefaultSources() []Source {
	return []Source{
		// Primary. Low volume, no interpretation, moves the market by itself.
		{Name: "Fed Para Politikası", URL: "https://www.federalreserve.gov/feeds/press_monetary.xml", Category: "makro", Tier: TierPrimary, Enabled: true},
		{Name: "Fed Konuşmalar", URL: "https://www.federalreserve.gov/feeds/speeches.xml", Category: "makro", Tier: TierPrimary, Enabled: true},
		{Name: "ECB", URL: "https://www.ecb.europa.eu/rss/press.html", Category: "makro", Tier: TierPrimary, Enabled: true},
		{Name: "BoJ", URL: "https://www.boj.or.jp/en/rss/whatsnew.xml", Category: "makro", Tier: TierPrimary, Enabled: true},
		{Name: "ABD Göstergeler", URL: "https://www.census.gov/economic-indicators/indicator.xml", Category: "makro", Tier: TierPrimary, Enabled: true},
		{Name: "EIA Enerji", URL: "https://www.eia.gov/rss/todayinenergy.xml", Category: "emtia", Tier: TierPrimary, Enabled: true},

		// Desk.
		{Name: "Foreks", URL: "https://www.foreks.com/rss", Category: "makro", Tier: TierDesk, Enabled: true, Turkish: true},
		{Name: "ForexLive", URL: "https://www.forexlive.com/feed/", Category: "forex", Tier: TierDesk, Enabled: true},

		// Wire.
		{Name: "AA Ekonomi", URL: "https://www.aa.com.tr/tr/rss/default?cat=ekonomi", Category: "makro", Tier: TierWire, Enabled: true, Turkish: true},
		{Name: "MarketWatch", URL: "https://feeds.content.dowjones.io/public/rss/mw_topstories", Category: "makro", Tier: TierWire, Enabled: true},
		{Name: "Investing.com", URL: "https://www.investing.com/rss/news.rss", Category: "makro", Tier: TierWire, Enabled: true},
		{Name: "Investing Forex", URL: "https://www.investing.com/rss/news_1.rss", Category: "forex", Tier: TierWire, Enabled: true},

		// Crypto.
		// CoinDesk puts a check for robots before its feed since December 2026.
		{Name: "CoinDesk", URL: "https://www.coindesk.com/arc/outboundfeeds/rss/", Category: "kripto", Tier: TierCrypto},
		{Name: "Cointelegraph", URL: "https://cointelegraph.com/rss", Category: "kripto", Tier: TierCrypto, Enabled: true},
		{Name: "Decrypt", URL: "https://decrypt.co/feed", Category: "kripto", Tier: TierCrypto, Enabled: true},
		{Name: "CryptoSlate", URL: "https://cryptoslate.com/feed/", Category: "kripto", Tier: TierCrypto, Enabled: true},
		{Name: "Bitcoin Magazine", URL: "https://bitcoinmagazine.com/feed", Category: "kripto", Tier: TierCrypto, Enabled: true},
		{Name: "Bazzi Crypto Topluluğu", URL: "https://t.me/s/bazzicryptotoplulugu", Category: "kripto", Tier: TierCrypto, Kind: KindTelegram, Enabled: true, Turkish: true},
	}
}

// TierOrder ranks tiers for display, most authoritative first.
var TierOrder = map[string]int{TierPrimary: 0, TierDesk: 1, TierWire: 2, TierCrypto: 3}

// Collector polls feeds and writes what it finds into the store.
type Collector struct {
	store *store.Store
	hc    *http.Client

	// Feeds supplies what to poll. It reads the union of every account's
	// enabled sources, so a feed two people follow is downloaded once and its
	// headlines serve both. Replaced in tests.
	Feeds func() ([]Source, error)

	// OnNew is called after a poll that produced fresh headlines, so the panel
	// can be told without waiting for its next refresh.
	OnNew func(added int)

	// get downloads one source; replaced in tests.
	get func(ctx context.Context, s Source) ([]store.NewsItem, error)

	// Health is told how each source fared, for the Sistem page. A source
	// that fails is a warning there, not a failure: the others still feed the
	// panel; one left alone after a refusal keeps its warning until it is
	// asked again, and one switched off leaves the page. Nil reports nowhere.
	Health *health.Board

	mu sync.Mutex
	// refused holds until when each feed that said no is left alone. A
	// publisher that refuses automated readers has said so; it is not asked
	// again until then — FXStreet had been asked every five minutes for a
	// month (2,235 refusals, 2026-12-05), CoinDesk for as long as it answered
	// "too many requests" (1,158 in four days, 2026-12-23).
	refused map[string]time.Time
}

// refuseFor is how long a feed that refused is left alone, and restFor one that
// said it was asked too often.
const (
	refuseFor = 6 * time.Hour
	restFor   = time.Hour
)

// leaveFor is how long a feed with this answer is left alone, 0 for one worth
// asking again in the next round.
func (e statusError) leaveFor() time.Duration {
	switch int(e) {
	case http.StatusUnauthorized, http.StatusForbidden:
		return refuseFor
	case http.StatusTooManyRequests:
		return restFor
	}
	return 0
}

// statusError is a feed's answer other than 200.
type statusError int

func (e statusError) Error() string { return fmt.Sprintf("http %d", int(e)) }

// leftAlone reports whether url refused recently enough to be skipped.
func (c *Collector) leftAlone(url string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return now.Before(c.refused[url])
}

// Refused reports whether url turned the collector away recently and is
// being left alone.
func (c *Collector) Refused(url string) bool { return c.leftAlone(url, time.Now()) }

// New returns a collector that polls whatever the accounts have configured.
func New(st *store.Store) *Collector {
	// Feed addresses are user-supplied; see guard.go for why this client refuses
	// internal destinations.
	c := &Collector{store: st, hc: guardedClient(20 * time.Second)}
	c.get = c.fetch
	c.Feeds = func() ([]Source, error) {
		rows, err := st.AllEnabledNewsSources()
		if err != nil {
			return nil, err
		}
		out := make([]Source, 0, len(rows))
		for _, r := range rows {
			out = append(out, Source{
				Name: r.Name, URL: r.URL, Category: r.Category,
				Tier: r.Tier, Kind: r.Kind, Enabled: r.Enabled,
			})
		}
		return out, nil
	}
	return c
}

// InTurkish are the addresses of the starting feeds that write in Turkish.
func InTurkish() map[string]bool {
	out := map[string]bool{}
	for _, d := range DefaultSources() {
		if d.Turkish {
			out[d.URL] = true
		}
	}
	return out
}

// SeedFor gives an account the starting feed list the first time it is seen,
// the Turkish ones switched off for a reader of English.
func (c *Collector) SeedFor(owner string, english bool) error {
	defs := DefaultSources()
	rows := make([]store.NewsSource, 0, len(defs))
	for _, d := range defs {
		rows = append(rows, store.NewsSource{
			Name: d.Name, URL: d.URL, Category: d.Category,
			Tier: d.Tier, Kind: d.Kind, Enabled: d.Enabled && !(english && d.Turkish),
		})
	}
	return c.store.SeedNewsSources(owner, rows)
}

// Run polls every interval until ctx is cancelled, and prunes old headlines.
func (c *Collector) Run(ctx context.Context, every time.Duration) {
	if every <= 0 {
		every = 5 * time.Minute
	}
	t := time.NewTicker(every)
	defer t.Stop()
	c.Poll(ctx)
	prune := time.NewTicker(6 * time.Hour)
	defer prune.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.Poll(ctx)
		case <-prune.C:
			if n, err := c.store.PruneNews(60 * 24 * time.Hour); err == nil && n > 0 {
				log.Printf("news: %d eski başlık silindi (favoriler korundu)", n)
			}
		}
	}
}

// pollConcurrency bounds how many feeds are downloaded at the same time.
//
// One goroutine per source is fine for a list fixed in code, but the list is
// meant to become something the panel edits, and then a long one would fire
// that many simultaneous TLS handshakes and downloads every single cycle. On a
// small cloud instance that is a burst worth avoiding. A cap keeps the load
// flat however many sources are configured: a longer list takes a little
// longer to work through rather than hitting harder.
const pollConcurrency = 8

// Poll fetches every enabled feed once and stores the results. Feeds are
// fetched concurrently, up to pollConcurrency at a time.
func (c *Collector) Poll(ctx context.Context) int {
	sources, err := c.Feeds()
	if err != nil {
		log.Printf("news: kaynak listesi okunamadı: %v", err)
		return 0
	}
	type result struct {
		items     []store.NewsItem
		err       error
		name, url string
	}
	enabled := map[string]bool{}
	for _, s := range sources {
		if s.Enabled {
			enabled["news:"+s.Name] = true
		}
	}
	c.Health.Prune("news:", func(key string) bool { return enabled[key] })
	ch := make(chan result, len(sources))
	sem := make(chan struct{}, pollConcurrency)
	var live int
	now := time.Now()
	for _, s := range sources {
		if !s.Enabled || c.leftAlone(s.URL, now) {
			continue
		}
		live++
		go func(s Source) {
			// Every goroutine must report exactly once, or the collecting loop
			// below waits for a result that never comes — so a cancellation
			// while queued still sends.
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				ch <- result{nil, ctx.Err(), s.Name, s.URL}
				return
			}
			defer func() { <-sem }()
			items, err := c.get(ctx, s)
			ch <- result{items, err, s.Name, s.URL}
		}(s)
	}

	var all []store.NewsItem
	for i := 0; i < live; i++ {
		r := <-ch
		key := "news:" + r.name
		c.Health.Define(key, health.GroupNews, r.name, 0)
		if r.err != nil {
			c.Health.Warn(key, r.err.Error())
			// One dead feed must not silence the rest.
			var se statusError
			if errors.As(r.err, &se) && se.leaveFor() > 0 {
				c.mu.Lock()
				if c.refused == nil {
					c.refused = map[string]time.Time{}
				}
				c.refused[r.url] = now.Add(se.leaveFor())
				c.mu.Unlock()
				log.Printf("news: %s: %v — %s boyunca sorulmayacak", r.name, r.err, se.leaveFor())
				c.Health.Warn(key, fmt.Sprintf("%v — %s boyunca sorulmayacak", r.err, se.leaveFor()))
				continue
			}
			log.Printf("news: %s: %v", r.name, r.err)
			continue
		}
		c.Health.OK(key, fmt.Sprintf("%d başlık", len(r.items)))
		all = append(all, r.items...)
	}
	if len(all) == 0 {
		return 0
	}
	added, err := c.store.PutNews(all)
	if err != nil {
		log.Printf("news: kayıt: %v", err)
		return 0
	}
	if added > 0 && c.OnNew != nil {
		c.OnNew(added)
	}
	return added
}

func (c *Collector) fetch(ctx context.Context, s Source) ([]store.NewsItem, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return nil, err
	}
	// Several publishers answer 403 to a bare Go client.
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; trader-terminal/1.0)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, */*;q=0.8")
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if s.Kind == KindTelegram {
		return parseTelegram(body, s.Name, s.URL)
	}
	return parse(body, s.Name, s.URL)
}

/* ── feed parsing ───────────────────────────────────────────────────────── */

// feed covers RSS 2.0 and Atom in one shape; the fields that do not apply to a
// given format simply stay empty.
type feed struct {
	Channel struct {
		Items []rawItem `xml:"item"`
	} `xml:"channel"`
	Entries []rawItem `xml:"entry"`
}

type rawItem struct {
	Title string `xml:"title"`
	// RSS puts the URL in the element's text, Atom in an href attribute; one
	// field has to capture both because they share the tag name.
	Link        link   `xml:"link"`
	GUID        string `xml:"guid"`
	ID          string `xml:"id"`
	Description string `xml:"description"`
	Summary     string `xml:"summary"`
	Content     string `xml:"encoded"`
	PubDate     string `xml:"pubDate"`
	Published   string `xml:"published"`
	Updated     string `xml:"updated"`
	Date        string `xml:"date"`
}

type link struct {
	Href string `xml:"href,attr"`
	Text string `xml:",chardata"`
}

// URL prefers RSS's element text and falls back to Atom's href.
func (l link) URL() string { return firstNonEmpty(l.Text, l.Href) }

// toUTF8 repairs a feed's text for the decoder, which reads UTF-8 only.
// Feeds declare one charset and write another: EIA's says ISO-8859-1 and is
// UTF-8 most days, until a Windows quote mark (0x92) arrives — and the whole
// feed failed to parse, 1,260 times in 30 days (2026-12-05). Every valid UTF-8
// sequence is kept; a byte that starts none is read as Windows-1252, where
// such stray bytes come from (it agrees with ISO-8859-1 on every letter).
func toUTF8(b []byte) []byte {
	if utf8.Valid(b) {
		return b
	}
	out := make([]byte, 0, len(b)+len(b)/8)
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		if r == utf8.RuneError && n == 1 {
			r = rune(b[0])
			if r >= 0x80 && r <= 0x9f {
				if w := cp1252[r-0x80]; w != 0 {
					r = w
				}
			}
		}
		out = utf8.AppendRune(out, r)
		b = b[n:]
	}
	return out
}

// cp1252 is what Windows-1252 puts at 0x80–0x9F, where ISO-8859-1 has
// control codes; zero where it has nothing.
var cp1252 = [32]rune{
	0x20AC, 0, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017D, 0,
	0, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0, 0x017E, 0x0178,
}

func parse(body []byte, source, feedURL string) ([]store.NewsItem, error) {
	var f feed
	body = toUTF8(body)
	dec := xml.NewDecoder(strings.NewReader(string(body)))
	dec.Strict = false
	// Feeds in the wild declare charsets Go does not know; the text is
	// overwhelmingly UTF-8 anyway, so pass the bytes through unchanged.
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("çözümlenemedi: %w", err)
	}

	raw := f.Channel.Items
	raw = append(raw, f.Entries...)
	out := make([]store.NewsItem, 0, len(raw))
	for _, r := range raw {
		title := clean(r.Title)
		if title == "" {
			continue
		}
		url := r.Link.URL()
		key := firstNonEmpty(r.GUID, r.ID, url, title)
		published := parseTime(firstNonEmpty(r.PubDate, r.Published, r.Updated, r.Date))
		if published.IsZero() {
			published = time.Now().UTC()
		}
		summary := clean(firstNonEmpty(r.Description, r.Summary, r.Content))
		out = append(out, store.NewsItem{
			ID:        id(feedURL, key),
			Source:    source,
			Feed:      feedURL,
			Title:     title,
			URL:       WebURL(url),
			Summary:   truncate(summary, 400),
			Symbols:   detectSymbols(title + " " + summary),
			Published: published.UTC(),
		})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Published.After(out[b].Published) })
	return out, nil
}

/* ── Telegram channel preview parsing ──────────────────────────────────── */

// The public preview at t.me/s/<channel> is server-rendered HTML, one
// tgme_widget_message_wrap block per post. Each block holds the message text
// in one div and its permalink/timestamp in a fixed spot in the footer; there
// is no JSON endpoint for a public channel that does not require a bot token,
// so this reads the same markup a browser would.
var (
	tgTextRe = regexp.MustCompile(`(?s)tgme_widget_message_text[^"]*"[^>]*>(.*?)</div>`)
	tgMetaRe = regexp.MustCompile(`(?s)tgme_widget_message_date"\s+href="([^"]+)"><time datetime="([^"]+)"`)
)

func parseTelegram(body []byte, source, feedURL string) ([]store.NewsItem, error) {
	chunks := strings.Split(string(body), "tgme_widget_message_wrap")
	out := make([]store.NewsItem, 0, len(chunks))
	for _, chunk := range chunks {
		tm := tgTextRe.FindStringSubmatch(chunk)
		mm := tgMetaRe.FindStringSubmatch(chunk)
		if tm == nil || mm == nil {
			continue // a media-only post has no text div; skip rather than guess a title
		}
		text := clean(tm[1])
		if text == "" {
			continue
		}
		url := mm[1]
		published := parseTime(mm[2])
		if published.IsZero() {
			published = time.Now().UTC()
		}
		out = append(out, store.NewsItem{
			ID:        id(feedURL, url),
			Source:    source,
			Feed:      feedURL,
			Title:     truncate(text, 120),
			URL:       WebURL(url),
			Summary:   truncate(text, 400),
			Symbols:   detectSymbols(text),
			Published: published.UTC(),
		})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Published.After(out[b].Published) })
	return out, nil
}

// id derives a headline's key from the feed's address and the item's own key.
// The address, not the source's name: a name is whatever an account typed, so
// a feed named after another one would otherwise produce its ids and overwrite
// its headlines.
func id(feedURL, key string) string {
	sum := sha1.Sum([]byte(feedURL + "\x00" + key))
	return hex.EncodeToString(sum[:12])
}

var timeLayouts = []string{
	time.RFC1123Z, time.RFC1123, time.RFC3339, time.RFC822Z, time.RFC822,
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST",
	"2006-01-02T15:04:05Z0700",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

// namedZones maps the US zone abbreviations that turn up in feed timestamps to
// their offsets. time.Parse cannot resolve an abbreviation it has no location
// for: rather than failing, it invents a zone of that name at UTC. An EIA
// release stamped "09:00:00 EST" then reads as 09:00 UTC and the headline
// appears five hours before it was published — wrong in a way nothing surfaces,
// because the timestamp still parses and still looks plausible.
var namedZones = strings.NewReplacer(
	" EST", " -0500", " EDT", " -0400",
	" CST", " -0600", " CDT", " -0500",
	" MST", " -0700", " MDT", " -0600",
	" PST", " -0800", " PDT", " -0700",
)

func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	// The rewritten form is tried first. Tried second it would never be reached:
	// the abbreviation layout matches the raw string happily, and it is exactly
	// that success — at the wrong offset — this is here to prevent. GMT and UTC
	// are left alone; time.Parse already resolves them to +0000.
	for _, cand := range [2]string{namedZones.Replace(s), s} {
		for _, l := range timeLayouts {
			if t, err := time.Parse(l, cand); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

var tagRe = regexp.MustCompile(`<[^>]*>`)
var spaceRe = regexp.MustCompile(`\s+`)

// clean strips markup and collapses whitespace so a headline is one plain line.
func clean(s string) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// Cut on a rune boundary and prefer the last word break.
	cut := s[:n]
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return strings.ToValidUTF8(cut, "") + "…"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// instruments maps the words a headline actually uses onto the canonical symbol
// the rest of the app speaks, so a story can be filtered next to its chart.
var instruments = []struct {
	symbol string
	words  []string
}{
	{"binance:BTCUSDT", []string{"bitcoin", "btc"}},
	{"binance:ETHUSDT", []string{"ethereum", "ether", "eth"}},
	{"binance:SOLUSDT", []string{"solana", "sol"}},
	{"binance:XRPUSDT", []string{"xrp", "ripple"}},
	{"binance:BNBUSDT", []string{"bnb", "binance coin"}},
	{"binance:DOGEUSDT", []string{"dogecoin", "doge"}},
	{"binance:ADAUSDT", []string{"cardano", "ada"}},

	// More crypto. Each entry was checked against Binance's live spot pair
	// list before being added — a coin Binance has delisted would sit here
	// looking valid and fail silently the moment someone clicked "Ekle" on it.
	// Keywords lean on the full project name rather than the bare ticker
	// wherever the ticker doubles as an ordinary word ("arb" is arbitrage
	// slang, "gmt" is a timezone, "flow"/"theta"/"quant"/"curve" are core
	// trading vocabulary) — a coin whose only safe name is unusably generic
	// (Optimism, Render, Compound, Stacks, "S" for Sonic) is left off rather
	// than mistagged onto half the desk's headlines.
	{"binance:LINKUSDT", []string{"chainlink"}},
	{"binance:DOTUSDT", []string{"polkadot"}},
	{"binance:POLUSDT", []string{"polygon"}},
	{"binance:AVAXUSDT", []string{"avalanche", "avax"}},
	{"binance:LTCUSDT", []string{"litecoin"}},
	{"binance:TRXUSDT", []string{"tron coin", "trx"}},
	{"binance:SHIBUSDT", []string{"shiba inu", "shib"}},
	{"binance:UNIUSDT", []string{"uniswap"}},
	{"binance:ATOMUSDT", []string{"cosmos coin", "atom coin"}},
	{"binance:ETCUSDT", []string{"ethereum classic"}},
	{"binance:FILUSDT", []string{"filecoin"}},
	{"binance:APTUSDT", []string{"aptos"}},
	{"binance:ARBUSDT", []string{"arbitrum"}},
	{"binance:NEARUSDT", []string{"near protocol"}},
	{"binance:ICPUSDT", []string{"internet computer"}},
	{"binance:HBARUSDT", []string{"hedera"}},
	{"binance:VETUSDT", []string{"vechain"}},
	{"binance:ALGOUSDT", []string{"algorand"}},
	{"binance:SUIUSDT", []string{"sui blockchain", "sui coin"}},
	{"binance:INJUSDT", []string{"injective"}},
	{"binance:IMXUSDT", []string{"immutable x"}},
	{"binance:SANDUSDT", []string{"the sandbox"}},
	{"binance:MANAUSDT", []string{"decentraland"}},
	{"binance:AAVEUSDT", []string{"aave"}},
	{"binance:LDOUSDT", []string{"lido finance"}},
	{"binance:RUNEUSDT", []string{"thorchain"}},
	{"binance:EGLDUSDT", []string{"multiversx"}},
	{"binance:XTZUSDT", []string{"tezos"}},
	{"binance:CHZUSDT", []string{"chiliz"}},
	{"binance:KAVAUSDT", []string{"kava coin"}},
	{"binance:MINAUSDT", []string{"mina protocol"}},
	{"binance:ZECUSDT", []string{"zcash"}},
	{"binance:WLDUSDT", []string{"worldcoin"}},
	{"binance:PEPEUSDT", []string{"pepe coin", "pepecoin"}},
	{"binance:FLOKIUSDT", []string{"floki"}},
	{"binance:BONKUSDT", []string{"bonk coin"}},
	{"binance:JUPUSDT", []string{"jupiter exchange"}},
	{"binance:PYTHUSDT", []string{"pyth network"}},
	{"binance:SEIUSDT", []string{"sei network"}},
	{"binance:TIAUSDT", []string{"celestia"}},
	{"binance:STRKUSDT", []string{"starknet"}},
	{"binance:ORDIUSDT", []string{"bitcoin ordinals", "ordinals"}},
	{"binance:WIFUSDT", []string{"dogwifhat"}},
	{"binance:ENAUSDT", []string{"ethena"}},
	{"binance:ONDOUSDT", []string{"ondo finance"}},
	{"binance:NOTUSDT", []string{"notcoin"}},
	{"binance:JASMYUSDT", []string{"jasmycoin", "jasmy coin"}},
	{"binance:GALAUSDT", []string{"gala games"}},
	{"binance:ENJUSDT", []string{"enjin"}},
	{"binance:1INCHUSDT", []string{"1inch"}},
	{"binance:SNXUSDT", []string{"synthetix"}},
	{"binance:YFIUSDT", []string{"yearn finance", "yearn.finance"}},
	{"binance:BATUSDT", []string{"basic attention token"}},
	{"binance:ZILUSDT", []string{"zilliqa"}},
	{"binance:KSMUSDT", []string{"kusama"}},
	{"binance:AXSUSDT", []string{"axie infinity"}},
	{"binance:APEUSDT", []string{"apecoin"}},
	{"binance:DYDXUSDT", []string{"dydx"}},
	{"binance:CFXUSDT", []string{"conflux"}},
	{"binance:CAKEUSDT", []string{"pancakeswap"}},
	{"binance:LUNCUSDT", []string{"terra classic"}},
	{"binance:LUNAUSDT", []string{"terra luna"}},
	{"binance:GNOUSDT", []string{"gnosis chain", "gnosis coin"}},
	{"binance:ANKRUSDT", []string{"ankr network"}},
	{"binance:SKLUSDT", []string{"skale network"}},
	{"binance:STORJUSDT", []string{"storj"}},
	{"binance:CELRUSDT", []string{"celer network"}},
	{"binance:KNCUSDT", []string{"kyber network"}},
	{"binance:BANDUSDT", []string{"band protocol"}},
	{"binance:ARUSDT", []string{"arweave"}},
	{"binance:ETHFIUSDT", []string{"ether.fi", "etherfi"}},
	{"binance:BOMEUSDT", []string{"book of meme"}},
	{"binance:TAOUSDT", []string{"bittensor"}},
	{"binance:ZKUSDT", []string{"zksync"}},
	{"binance:EIGENUSDT", []string{"eigenlayer"}},
	{"binance:VIRTUALUSDT", []string{"virtuals protocol"}},
	{"binance:AEROUSDT", []string{"aerodrome finance"}},
	{"binance:MEUSDT", []string{"magic eden"}},

	{"yahoo:EURUSD=X", []string{"eur/usd", "eurusd", "euro"}},
	{"yahoo:GBPUSD=X", []string{"gbp/usd", "gbpusd", "sterling", "pound"}},
	{"yahoo:USDJPY=X", []string{"usd/jpy", "usdjpy", "yen"}},
	{"yahoo:USDTRY=X", []string{"usd/try", "usdtry", "lira", "türk lirası"}},
	{"binancef:XAUUSDT", []string{"gold", "altın", "xau"}},
	{"binancef:XAGUSDT", []string{"silver", "gümüş", "xag"}},
	{"binancef:CLUSDT", []string{"crude", "oil", "petrol", "wti"}},
	{"hl:SP500", []string{"s&p 500", "s&p500", "sp500"}},
	// Not a bare "nasdaq": every Nasdaq-listed company's headline says it.
	{"hl:XYZ100", []string{"nasdaq 100", "nasdaq-100", "nasdaq100"}},

	// Popular US large-caps. Same rule as the crypto block: a name that
	// doubles as ordinary financial vocabulary is left off rather than
	// mistagged — no bare "target" (every price-target headline), "meta"
	// (metadata, meta-analysis), "square" (a shape), "snowflake" (weather,
	// political slang), "oracle" (a database term and a blockchain term
	// before it is ever this company), or "shop" (any retail headline).
	{"yahoo:AAPL", []string{"apple inc", "aapl"}},
	{"yahoo:MSFT", []string{"microsoft"}},
	{"yahoo:GOOGL", []string{"google", "alphabet inc"}},
	{"yahoo:AMZN", []string{"amazon.com", "amazon inc"}},
	{"yahoo:NVDA", []string{"nvidia"}},
	{"yahoo:TSLA", []string{"tesla"}},
	{"yahoo:META", []string{"meta platforms", "facebook"}},
	{"yahoo:NFLX", []string{"netflix"}},
	{"yahoo:AMD", []string{"advanced micro devices"}},
	{"yahoo:INTC", []string{"intel corp", "intel corporation"}},
	{"yahoo:JPM", []string{"jpmorgan", "jp morgan"}},
	{"yahoo:BAC", []string{"bank of america"}},
	{"yahoo:V", []string{"visa inc"}},
	{"yahoo:MA", []string{"mastercard"}},
	{"yahoo:CRM", []string{"salesforce"}},
	{"yahoo:ADBE", []string{"adobe"}},
	{"yahoo:CSCO", []string{"cisco"}},
	{"yahoo:IBM", []string{"ibm"}},
	{"yahoo:UBER", []string{"uber"}},
	{"yahoo:ABNB", []string{"airbnb"}},
	{"yahoo:SBUX", []string{"starbucks"}},
	{"yahoo:MCD", []string{"mcdonald's", "mcdonalds"}},
	{"yahoo:NKE", []string{"nike inc"}},
	{"yahoo:BA", []string{"boeing"}},
	{"yahoo:F", []string{"ford motor"}},
	{"yahoo:GM", []string{"general motors"}},
	{"yahoo:XOM", []string{"exxon", "exxonmobil"}},
	{"yahoo:CVX", []string{"chevron"}},
	{"yahoo:JNJ", []string{"johnson & johnson", "johnson and johnson"}},
	{"yahoo:PFE", []string{"pfizer"}},
	{"yahoo:COST", []string{"costco"}},
	{"yahoo:HD", []string{"home depot"}},
	{"yahoo:WMT", []string{"walmart"}},
	{"yahoo:DIS", []string{"walt disney", "disney"}},
	{"yahoo:KO", []string{"coca-cola", "coca cola"}},
	{"yahoo:PEP", []string{"pepsico"}},
	{"yahoo:PYPL", []string{"paypal"}},
	{"yahoo:COIN", []string{"coinbase"}},
	{"yahoo:MSTR", []string{"microstrategy"}},
	{"yahoo:PLTR", []string{"palantir"}},
	{"yahoo:QCOM", []string{"qualcomm"}},
	{"yahoo:TXN", []string{"texas instruments"}},
	{"yahoo:AVGO", []string{"broadcom"}},
	{"yahoo:MU", []string{"micron"}},
	{"yahoo:BABA", []string{"alibaba"}},
	{"yahoo:TSM", []string{"tsmc", "taiwan semiconductor"}},
}

// wordRe matches a term as a whole word so "eth" does not fire on "ethics".
var wordCache sync.Map // string -> *regexp.Regexp

func wordRe(w string) *regexp.Regexp {
	if v, ok := wordCache.Load(w); ok {
		return v.(*regexp.Regexp)
	}
	re := regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}])` + regexp.QuoteMeta(w) + `($|[^\p{L}\p{N}])`)
	wordCache.Store(w, re)
	return re
}

// detectSymbols tags a headline with the instruments it mentions. It is a
// convenience for filtering, never a claim about what moved a market.
func detectSymbols(text string) []string {
	var out []string
	for _, in := range instruments {
		for _, w := range in.words {
			if wordRe(w).MatchString(text) {
				out = append(out, in.symbol)
				break
			}
		}
	}
	return out
}
