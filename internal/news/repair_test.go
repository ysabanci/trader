package news

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"trader/internal/health"
	"trader/internal/store"
)

// TestParseReadsAFeedsStrayWindowsBytes: EIA's feed says ISO-8859-1 and is
// UTF-8 until a Windows quote mark arrives; it parses, the quote reads as
// one, and the UTF-8 around it is kept.
func TestParseReadsAFeedsStrayWindowsBytes(t *testing.T) {
	body := []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\" ?>\n<rss version=\"2.0\"><channel>" +
		"<item><title>Today\x92s energy \x96 caf\xe9 and fa\xc3\xa7ade</title><link>https://www.eia.gov/a</link></item>" +
		"</channel></rss>")
	items, err := parse(body, "EIA Enerji", "https://www.eia.gov/rss/todayinenergy.xml")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Title != "Today’s energy – café and façade" {
		t.Fatalf("%+v", items)
	}
}

// TestARefusingFeedIsLeftAlone: a feed that answers 403 is not asked again on
// the next round; one that fails otherwise (500) is, and the others go on.
func TestARefusingFeedIsLeftAlone(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "news.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c := New(st)
	c.Health = health.New()
	c.Feeds = func() ([]Source, error) {
		return []Source{
			{Name: "Ret", URL: "https://refuses.example/rss", Enabled: true},
			{Name: "Bozuk", URL: "https://broken.example/rss", Enabled: true},
			{Name: "Sağlam", URL: "https://fine.example/rss", Enabled: true},
		}, nil
	}
	var mu sync.Mutex
	asked := map[string]int{}
	c.get = func(_ context.Context, s Source) ([]store.NewsItem, error) {
		mu.Lock()
		asked[s.Name]++
		mu.Unlock()
		switch s.Name {
		case "Ret":
			return nil, statusError(403)
		case "Bozuk":
			return nil, statusError(500)
		}
		return nil, nil
	}
	c.Poll(context.Background())
	c.Poll(context.Background())
	if asked["Ret"] != 1 || asked["Bozuk"] != 2 || asked["Sağlam"] != 2 {
		t.Fatalf("sorulma sayıları: %v", asked)
	}

	// The Sistem page: each source on its own line, a failing one a warning.
	lines := map[string]health.Check{}
	for _, l := range c.Health.Snapshot() {
		lines[l.Name] = l
	}
	if l := lines["Ret"]; l.Group != health.GroupNews || l.State != health.Warn || !strings.Contains(l.Err, "boyunca sorulmayacak") {
		t.Errorf("Ret: %+v", l)
	}
	if l := lines["Bozuk"]; l.State != health.Warn || l.Err == "" {
		t.Errorf("Bozuk: %+v", l)
	}
	if l := lines["Sağlam"]; l.State != health.OK || l.Detail != "0 başlık" {
		t.Errorf("Sağlam: %+v", l)
	}

	// Switched off: no longer a line.
	c.Feeds = func() ([]Source, error) {
		return []Source{{Name: "Sağlam", URL: "https://fine.example/rss", Enabled: true}, {Name: "Bozuk", URL: "https://broken.example/rss"}}, nil
	}
	c.Poll(context.Background())
	if s := c.Health.Snapshot(); len(s) != 1 || s[0].Name != "Sağlam" {
		t.Errorf("kapatılan kaynaklar sayfada kaldı: %+v", s)
	}
}
