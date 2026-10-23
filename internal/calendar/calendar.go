// Package calendar keeps the week's economic calendar and warns ahead of the
// releases a prop trader has to stand aside for.
//
// The source is ForexFactory's weekly export. It is what prop firms point at
// when they say "red folder news", it needs no key, and its impact grading is
// the one those firms' news rules are written against. It is rate limited — a
// few requests per five minutes, answered with Retry-After past that — so the
// calendar is downloaded about once an hour and served from the database.
package calendar

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"trader/internal/store"
)

// FeedURL is the current week's export. There is no next-week file; the new
// week appears in this one when the old one ends.
const FeedURL = "https://nfs.faireconomy.media/ff_calendar_thisweek.xml"

// Source names the calendar on the page.
const Source = "ForexFactory"

const (
	// refreshEvery is the normal download interval. Times rarely move within
	// a week, and the source asks to be polled sparingly.
	refreshEvery = time.Hour
	// retryAfterError is how soon a failed download is tried again.
	retryAfterError = 10 * time.Minute
	// freshOnStart skips the download at start-up when the stored copy is this
	// recent: a deploy or a crash loop must not spend the source's allowance.
	freshOnStart = 30 * time.Minute
	// keepFor is how long past events stay stored.
	keepFor = 120 * 24 * time.Hour
)

// Collector downloads the calendar into the store.
type Collector struct {
	store *store.Store
	hc    *http.Client
	URL   string
	now   func() time.Time

	// OnUpdate is told after a download changed what is stored.
	OnUpdate func()

	mu      sync.Mutex
	lastErr string
	lastTry time.Time
}

// New returns a collector reading FeedURL.
func New(st *store.Store) *Collector {
	return &Collector{store: st, hc: &http.Client{Timeout: 20 * time.Second}, URL: FeedURL, now: time.Now}
}

// Status says when the calendar was last stored and why the last attempt
// failed, if it did.
func (c *Collector) Status() (updated time.Time, lastErr string) {
	updated, _ = c.store.CalendarUpdated()
	c.mu.Lock()
	defer c.mu.Unlock()
	return updated, c.lastErr
}

// Run downloads now (unless the stored copy is fresh) and then about hourly,
// until ctx ends.
func (c *Collector) Run(ctx context.Context) {
	wait := time.Duration(0)
	if up, err := c.store.CalendarUpdated(); err == nil && c.now().Sub(up) < freshOnStart {
		wait = freshOnStart - c.now().Sub(up)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = refreshEvery
		if _, err := c.Fetch(ctx); err != nil {
			log.Printf("calendar: %v", err)
			wait = retryAfterError
			var rl *rateLimited
			if errors.As(err, &rl) && rl.wait > wait {
				wait = rl.wait
			}
		}
	}
}

// rateLimited carries the source's own Retry-After.
type rateLimited struct{ wait time.Duration }

func (e *rateLimited) Error() string {
	return fmt.Sprintf("kaynak istek sınırına takıldı, %s sonra tekrar", e.wait)
}

// Fetch downloads the week once and stores it.
func (c *Collector) Fetch(ctx context.Context) (int, error) {
	n, err := c.fetch(ctx)
	c.mu.Lock()
	c.lastTry = c.now()
	if err != nil {
		c.lastErr = err.Error()
	} else {
		c.lastErr = ""
	}
	c.mu.Unlock()
	if err == nil && n > 0 && c.OnUpdate != nil {
		c.OnUpdate()
	}
	return n, err
}

func (c *Collector) fetch(ctx context.Context) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; trader-terminal/1.0)")
	req.Header.Set("Accept", "application/xml, text/xml;q=0.9, */*;q=0.5")
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		return 0, &rateLimited{wait: retryAfter(resp.Header.Get("Retry-After"))}
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, err
	}
	events, err := Parse(body)
	if err != nil {
		return 0, err
	}
	// An empty week is not news, it is a broken download — a denial page
	// served with 200 parses to nothing. Storing it would wipe nothing (the
	// span is empty) but it must not read as a successful refresh either.
	if len(events) == 0 {
		return 0, errors.New("takvim boş geldi")
	}
	now := c.now()
	if err := c.store.ReplaceCalendar(events, now); err != nil {
		return 0, err
	}
	if _, err := c.store.PruneCalendar(now, keepFor); err != nil {
		log.Printf("calendar: eski olaylar silinemedi: %v", err)
	}
	return len(events), nil
}

func retryAfter(v string) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return 5 * time.Minute
}

/* ── parsing ────────────────────────────────────────────────────────────── */

type xmlWeek struct {
	Events []xmlEvent `xml:"event"`
}

type xmlEvent struct {
	Title    string `xml:"title"`
	Country  string `xml:"country"`
	Date     string `xml:"date"`
	Time     string `xml:"time"`
	Impact   string `xml:"impact"`
	Forecast string `xml:"forecast"`
	Previous string `xml:"previous"`
	URL      string `xml:"url"`
}

// Parse reads the weekly XML export. Its dates and clock times are GMT
// ("10-19-2026", "12:30pm"); a time that is not a clock reading ("All Day",
// "Tentative", "Day 2") leaves the event on its date with no moment.
func Parse(body []byte) ([]store.CalendarEvent, error) {
	var w xmlWeek
	dec := xml.NewDecoder(strings.NewReader(string(body)))
	// The file declares windows-1252. Its text is almost entirely ASCII; the
	// few bytes above it are mapped rather than rejected.
	dec.CharsetReader = func(label string, r io.Reader) (io.Reader, error) {
		b, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		if utf8.Valid(b) {
			return strings.NewReader(string(b)), nil
		}
		return strings.NewReader(cp1252(b)), nil
	}
	if err := dec.Decode(&w); err != nil {
		return nil, fmt.Errorf("takvim çözümlenemedi: %w", err)
	}
	out := make([]store.CalendarEvent, 0, len(w.Events))
	seen := map[string]int{}
	for _, x := range w.Events {
		title := strings.TrimSpace(x.Title)
		day, err := time.Parse("01-02-2006", strings.TrimSpace(x.Date))
		if title == "" || err != nil {
			continue
		}
		e := store.CalendarEvent{
			Currency: strings.ToUpper(strings.TrimSpace(x.Country)),
			Title:    title,
			Impact:   impact(x.Impact),
			Forecast: strings.TrimSpace(x.Forecast),
			Previous: strings.TrimSpace(x.Previous),
			URL:      safeURL(x.URL),
			Time:     day.UTC(),
		}
		clock := strings.TrimSpace(x.Time)
		if t, err := time.Parse("3:04pm", strings.ToLower(clock)); err == nil {
			e.Time = day.Add(time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute).UTC()
		} else if strings.EqualFold(clock, "Tentative") {
			e.Tentative = true
		} else {
			e.AllDay = true
		}
		// The key is the day, not the minute, so an event moved within its
		// day keeps its identity. Two of the same name on one day — a central
		// banker speaking twice — are numbered in the order listed.
		base := e.Currency + "\x00" + title + "\x00" + day.Format("2006-01-02")
		seen[base]++
		e.ID = id(fmt.Sprintf("%s\x00%d", base, seen[base]))
		out = append(out, e)
	}
	return out, nil
}

func impact(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "high":
		return store.ImpactHigh
	case "medium":
		return store.ImpactMedium
	case "holiday":
		return store.ImpactHoliday
	default:
		return store.ImpactLow
	}
}

// safeURL keeps only an absolute https link; the page renders it as one.
func safeURL(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "https://") {
		return v
	}
	return ""
}

func id(key string) string {
	sum := sha1.Sum([]byte(key))
	return hex.EncodeToString(sum[:10])
}

// cp1252 decodes windows-1252: Latin-1 except for the 0x80–0x9F block.
func cp1252(b []byte) string {
	const high = "€�‚ƒ„…†‡ˆ‰Š‹Œ�Ž��‘’“”•–—˜™š›œ�žŸ"
	table := []rune(high)
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		switch {
		case c < 0x80:
			sb.WriteByte(c)
		case c < 0xA0:
			sb.WriteRune(table[c-0x80])
		default:
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}
