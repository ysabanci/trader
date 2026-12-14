package store

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Headlines are downloaded once and shared, but an account is shown only the
// feeds it follows, under its own names, with its own stars. These tests pin
// that down, together with the move from name-keyed to address-keyed rows.

const (
	feedA = "https://a.example/rss"
	feedB = "https://b.example/rss"
)

func follow(t *testing.T, st *Store, owner, name, url string) {
	t.Helper()
	if err := st.AddNewsSource(owner, NewsSource{Name: name, URL: url, Category: "makro", Tier: "ajans", Enabled: true}); err != nil {
		t.Fatal(err)
	}
}

func headline(id, feed, title string) NewsItem {
	return NewsItem{ID: id, Source: "x", Feed: feed, Title: title, URL: "https://news.example/" + id,
		Published: time.Now().UTC()}
}

func titles(t *testing.T, st *Store, q NewsQuery) []string {
	t.Helper()
	items, err := st.News(q)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Title)
	}
	return out
}

func TestHeadlinesAreShownOnlyToAccountsFollowingTheFeed(t *testing.T) {
	st := isoStore(t)
	follow(t, st, ali, "A", feedA)
	follow(t, st, veli, "B", feedB)
	if _, err := st.PutNews([]NewsItem{headline("a1", feedA, "A haberi"), headline("b1", feedB, "B haberi")}); err != nil {
		t.Fatal(err)
	}

	if got := titles(t, st, NewsQuery{Owner: ali}); len(got) != 1 || got[0] != "A haberi" {
		t.Fatalf("ali yalnız A'yı görmeli: %v", got)
	}
	if got := titles(t, st, NewsQuery{Owner: veli}); len(got) != 1 || got[0] != "B haberi" {
		t.Fatalf("veli yalnız B'yi görmeli: %v", got)
	}
	// Naming another account's source does not reach its feed either.
	if got := titles(t, st, NewsQuery{Owner: veli, Sources: []string{"A"}}); len(got) != 0 {
		t.Fatalf("veli, takip etmediği kaynağı adıyla isteyip gördü: %v", got)
	}
	if got := titles(t, st, NewsQuery{}); len(got) != 0 {
		t.Fatalf("hesapsız sorgu boş dönmeli: %v", got)
	}
}

func TestHeadlinesCarryTheReadersOwnNameForTheFeed(t *testing.T) {
	st := isoStore(t)
	follow(t, st, ali, "Reuters", feedA)
	follow(t, st, veli, "Haber ajansı", feedA)
	if _, err := st.PutNews([]NewsItem{headline("a1", feedA, "Ortak")}); err != nil {
		t.Fatal(err)
	}
	for owner, want := range map[string]string{ali: "Reuters", veli: "Haber ajansı"} {
		items, err := st.News(NewsQuery{Owner: owner})
		if err != nil || len(items) != 1 {
			t.Fatalf("%s: %v %+v", owner, err, items)
		}
		if items[0].Source != want {
			t.Fatalf("%s kaynağı %q görmeli, %q gördü", owner, want, items[0].Source)
		}
	}
}

// The attack the address-keyed ids close: a feed named after someone else's
// source. Its rows get ids of their own, so the real headline is untouched and
// the account that follows the real feed never sees the impostor.
func TestAFeedNamedLikeAnotherCannotReplaceItsHeadlines(t *testing.T) {
	st := isoStore(t)
	follow(t, st, ali, "Reuters", feedA)
	follow(t, st, veli, "Reuters", feedB)
	if _, err := st.PutNews([]NewsItem{headline("real", feedA, "Gerçek başlık")}); err != nil {
		t.Fatal(err)
	}
	fake := headline("fake", feedB, "Sahte başlık")
	fake.URL = "https://phish.example/" // a different link, so no dedup either
	if _, err := st.PutNews([]NewsItem{fake}); err != nil {
		t.Fatal(err)
	}
	if got := titles(t, st, NewsQuery{Owner: ali}); len(got) != 1 || got[0] != "Gerçek başlık" {
		t.Fatalf("ali'nin Reuters'ı değişti: %v", got)
	}
}

func TestStarsBelongToTheAccountThatSetThem(t *testing.T) {
	st := isoStore(t)
	follow(t, st, ali, "A", feedA)
	follow(t, st, veli, "A", feedA)
	if _, err := st.PutNews([]NewsItem{headline("a1", feedA, "Ortak")}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNewsFavorite(ali, "a1", true); err != nil {
		t.Fatal(err)
	}

	mine, _ := st.News(NewsQuery{Owner: ali})
	theirs, _ := st.News(NewsQuery{Owner: veli})
	if !mine[0].Favorite || theirs[0].Favorite {
		t.Fatalf("yıldız ali'ye ait olmalı: ali=%v veli=%v", mine[0].Favorite, theirs[0].Favorite)
	}
	if got := titles(t, st, NewsQuery{Owner: veli, OnlyFavorites: true}); len(got) != 0 {
		t.Fatalf("veli'nin favorilerinde ali'nin yıldızı var: %v", got)
	}
	if got := titles(t, st, NewsQuery{Owner: ali, OnlyFavorites: true}); len(got) != 1 {
		t.Fatalf("ali'nin favorisi listede yok: %v", got)
	}

	// Unstarring is per account too.
	if err := st.SetNewsFavorite(veli, "a1", true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNewsFavorite(veli, "a1", false); err != nil {
		t.Fatal(err)
	}
	if mine, _ := st.News(NewsQuery{Owner: ali}); !mine[0].Favorite {
		t.Fatal("veli'nin yıldızı kaldırması ali'ninkini de kaldırdı")
	}
}

func TestAHeadlineFromAFeedNotFollowedCannotBeStarred(t *testing.T) {
	st := isoStore(t)
	follow(t, st, ali, "A", feedA)
	if _, err := st.PutNews([]NewsItem{headline("a1", feedA, "A haberi")}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNewsFavorite(veli, "a1", true); err == nil {
		t.Fatal("veli görmediği bir haberi yıldızlayabildi")
	}
	if err := st.SetNewsFavorite(ali, "yok", true); err == nil {
		t.Fatal("olmayan haber yıldızlandı")
	}
}

func TestPruneSparesAHeadlineAnyoneStarred(t *testing.T) {
	st := isoStore(t)
	follow(t, st, ali, "A", feedA)
	old := time.Now().UTC().AddDate(0, 0, -90)
	kept, gone := headline("kept", feedA, "Yıldızlı"), headline("gone", feedA, "Sıradan")
	kept.Published, gone.Published = old, old
	if _, err := st.PutNews([]NewsItem{kept, gone}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNewsFavorite(ali, "kept", true); err != nil {
		t.Fatal(err)
	}
	if n, err := st.PruneNews(60 * 24 * time.Hour); err != nil || n != 1 {
		t.Fatalf("bir başlık silinmeliydi: %d %v", n, err)
	}
	if got := titles(t, st, NewsQuery{Owner: ali}); len(got) != 1 || got[0] != "Yıldızlı" {
		t.Fatalf("yıldızlı başlık budandı: %v", got)
	}
}

// A story stored before ids followed the address is the same story when it is
// fetched again under its new id: one row, not two, and the star comes along.
func TestRefetchUnderTheNewIDReplacesTheOldRowAndKeepsItsStar(t *testing.T) {
	st := isoStore(t)
	follow(t, st, ali, "A", feedA)
	legacy := headline("eski", feedA, "Aynı haber")
	if _, err := st.PutNews([]NewsItem{legacy}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNewsFavorite(ali, "eski", true); err != nil {
		t.Fatal(err)
	}

	again := headline("yeni", feedA, "Aynı haber")
	again.URL = legacy.URL
	if _, err := st.PutNews([]NewsItem{again}); err != nil {
		t.Fatal(err)
	}
	items, err := st.News(NewsQuery{Owner: ali})
	if err != nil || len(items) != 1 {
		t.Fatalf("tek satır kalmalıydı: %v %+v", err, items)
	}
	if items[0].ID != "yeni" || !items[0].Favorite {
		t.Fatalf("yeni satır yıldızıyla kalmalıydı: %+v", items[0])
	}
}

// The upgrade of a database that predates all this: headlines filed by name,
// one shared star flag.
func TestUpgradeFilesOldHeadlinesByAddressAndKeepsEveryonesStars(t *testing.T) {
	path := filepath.Join(t.TempDir(), "eski.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	follow(t, st, ali, "A", feedA)
	follow(t, st, veli, "B", feedB)
	// One name pointing at two addresses: nothing says which a row came from.
	follow(t, st, ali, "İkili", "https://c1.example/rss")
	follow(t, st, veli, "İkili", "https://c2.example/rss")

	now := time.Now().UTC().UnixMilli()
	for _, row := range []struct {
		id, source string
		fav        int
	}{{"a-eski", "A", 1}, {"ikili-eski", "İkili", 0}} {
		if _, err := st.db.Exec(`INSERT INTO news (id, source, feed, title, url, summary, symbols, published, fetched, favorite)
			VALUES (?,?,'',?,?,'','',?,?,?)`, row.id, row.source, row.id, "https://news.example/"+row.id, now, now, row.fav); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.Exec(`DELETE FROM migrations WHERE name='news-per-owner'`); err != nil {
		t.Fatal(err)
	}
	st.Close()

	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var feed string
	if err := st.db.QueryRow(`SELECT feed FROM news WHERE id='a-eski'`).Scan(&feed); err != nil || feed != feedA {
		t.Fatalf("A'nın adresi bulunmalıydı: %q %v", feed, err)
	}
	if err := st.db.QueryRow(`SELECT feed FROM news WHERE id='ikili-eski'`).Scan(&feed); err != nil || feed != "" {
		t.Fatalf("iki adresli ad tahminle dosyalanmamalı: %q %v", feed, err)
	}
	for _, owner := range []string{ali, veli} {
		var n int
		if err := st.db.QueryRow(`SELECT COUNT(*) FROM news_favorites WHERE owner=? AND news_id='a-eski'`, owner).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%s eski yıldızını kaybetti: %d %v", owner, n, err)
		}
	}
	if got := titles(t, st, NewsQuery{Owner: ali, OnlyFavorites: true}); len(got) != 1 || got[0] != "a-eski" {
		t.Fatalf("ali eski favorisini görmeli: %v", got)
	}
}

// A list is read in pages, each continuing after the last headline of the one
// before. Headlines published in the same millisecond straddle a page's end
// more often than one would think (a feed stamps a batch with one time), and
// none of them may be skipped or shown twice.
func TestPagesContinueInsideARunPublishedTogether(t *testing.T) {
	st := isoStore(t)
	follow(t, st, ali, "A", feedA)
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	var batch []NewsItem
	for i := 0; i < 7; i++ {
		it := headline(string(rune('a'+i)), feedA, "h"+string(rune('a'+i)))
		it.Published = base // all at once
		batch = append(batch, it)
	}
	older := headline("z", feedA, "older")
	older.Published = base.Add(-time.Minute)
	batch = append(batch, older)
	if _, err := st.PutNews(batch); err != nil {
		t.Fatal(err)
	}

	var seen []string
	q := NewsQuery{Owner: ali, Limit: 3}
	for page := 0; page < 5; page++ {
		items, err := st.News(q)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) == 0 {
			break
		}
		for _, it := range items {
			seen = append(seen, it.Title)
		}
		last := items[len(items)-1]
		q.Before, q.BeforeID = last.Published, last.ID
	}
	want := "hg hf he hd hc hb ha older"
	if got := strings.Join(seen, " "); got != want {
		t.Fatalf("sayfalar:\n got %s\nwant %s", got, want)
	}
}
