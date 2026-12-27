package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func assetFS(app string) fstest.MapFS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<link rel="stylesheet" href="/style.css">` +
			`<a href="/login">giriş</a><script src="/lib/chart.js"></script><script src="/app.js" type="module"></script>`)},
		"app.js":       &fstest.MapFile{Data: []byte(app)},
		"style.css":    &fstest.MapFile{Data: []byte("body{}")},
		"lib/chart.js": &fstest.MapFile{Data: []byte("// lib")},
	}
}

func getAsset(h http.Handler, path string, etag string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	if etag != "" {
		r.Header.Set("If-None-Match", etag)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// TestPagesLinkVersionedAssets: a page links each script and stylesheet under
// /v/<its own version>/, so a cache holding the files of an earlier deploy
// can never answer for this one. Ordinary links are left alone.
func TestPagesLinkVersionedAssets(t *testing.T) {
	h := newAssetHandler(assetFS("// v1"))
	w := getAsset(h, "/", "")
	body := w.Body.String()
	v := func(n string) string { return "/v/" + h.ver[n] + "/" + n }
	for _, want := range []string{`href="` + v("style.css") + `"`, `src="` + v("lib/chart.js") + `"`, `src="` + v("app.js") + `"`, `href="/login"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("sayfada %s yok: %s", want, body)
		}
	}
	if strings.Contains(body, `src="/app.js"`) {
		t.Fatal("sürümsüz bağlantı kaldı")
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("sayfa önbelleği %q, no-cache olmalı", cc)
	}
}

// TestVersionedAssetIsKeptForGood: the current version's files may be cached
// indefinitely by the browser — but not by a shared cache, since most of them
// are for a signed-in browser only. An old version's address gets today's file
// with no-cache, so a page from before a deploy still works and keeps nothing.
func TestVersionedAssetIsKeptForGood(t *testing.T) {
	h := newAssetHandler(assetFS("// v1"))
	w := getAsset(h, "/v/"+h.ver["app.js"]+"/app.js", "")
	if w.Code != http.StatusOK || w.Body.String() != "// v1" {
		t.Fatalf("sürümlü dosya: %d %q", w.Code, w.Body.String())
	}
	if cc := w.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") || !strings.Contains(cc, "private") {
		t.Fatalf("sürümlü dosya önbelleği %q", cc)
	}
	if cc := getAsset(h, "/v/eski/app.js", "").Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("eski sürüm adresi %q ile sunuldu", cc)
	}
	if cc := getAsset(h, "/app.js", "").Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("sürümsüz adres %q ile sunuldu", cc)
	}
	tag := w.Header().Get("ETag")
	if c := getAsset(h, "/v/"+h.ver["app.js"]+"/app.js", tag).Code; c != http.StatusNotModified {
		t.Fatalf("ETag eşleşince %d, 304 olmalı", c)
	}
	if c := getAsset(h, "/v/"+h.ver["app.js"]+"/../../../etc/passwd", "").Code; c != http.StatusNotFound {
		t.Fatalf("dışarı kaçan yol %d döndü", c)
	}
}

// TestVersionFollowsContent: changing a file changes its version — that is
// the whole guarantee — and an unchanged file keeps its own, so a deploy
// costs a browser only what changed.
func TestVersionFollowsContent(t *testing.T) {
	a, b, c := newAssetHandler(assetFS("// v1")), newAssetHandler(assetFS("// v1")), newAssetHandler(assetFS("// v2"))
	if a.ver["app.js"] != b.ver["app.js"] {
		t.Fatal("aynı içerik farklı sürüm verdi")
	}
	if a.ver["app.js"] == c.ver["app.js"] {
		t.Fatal("değişen dosya sürümü değiştirmedi")
	}
	if a.ver["style.css"] != c.ver["style.css"] || a.ver["lib/chart.js"] != c.ver["lib/chart.js"] {
		t.Fatal("değişmeyen dosyanın sürümü değişti")
	}
}

// TestSignInFilesStayPublicWhenVersioned: the sign-in page loads its files
// from versioned addresses too, without a session; the panel's own files stay
// shut behind the same addresses.
func TestSignInFilesStayPublicWhenVersioned(t *testing.T) {
	e := newAuthEnv(t)
	for _, p := range []string{"/v/abc123/login.js", "/v/abc123/style.css", "/v/abc123/authpages.js"} {
		if w := e.do("GET", p, reqOpts{}); w.Code != http.StatusOK {
			t.Fatalf("%s oturumsuz %d döndü, 200 olmalı", p, w.Code)
		}
	}
	// The typeface style.css loads, on the sign-in pages as well.
	w := e.do("GET", "/v/abc123/lib/fonts/inter-latin-wght-normal.woff2", reqOpts{})
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "font/woff2" {
		t.Fatalf("yazı tipi oturumsuz: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	for _, p := range []string{"/v/abc123/app.js", "/v/abc123/index.html"} {
		if w := e.do("GET", p, reqOpts{}); w.Code != http.StatusUnauthorized {
			t.Fatalf("%s oturumsuz %d döndü, 401 olmalı", p, w.Code)
		}
	}
}

// TestUnknownPathOpensTheApp: the site is one page, so an address without a
// file extension that names no file opens the app; a missing file is still a
// 404, and so is a missing file under a version.
func TestUnknownPathOpensTheApp(t *testing.T) {
	h := newAssetHandler(assetFS("// v1"))
	for _, p := range []string{"/home", "/chart", "/journal/"} {
		w := getAsset(h, p, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `type="module"`) {
			t.Fatalf("%s: %d %q", p, w.Code, w.Body.String())
		}
	}
	for _, p := range []string{"/missing.js", "/v/" + h.ver["app.js"] + "/missing", "/lib"} {
		if w := getAsset(h, p, ""); w.Code != http.StatusNotFound {
			t.Fatalf("%s: %d, 404 bekleniyordu", p, w.Code)
		}
	}
}

// TestPagePathsOpenTheApp: the app's own addresses open it, deep ones too,
// and one holding a symbol with a dot (DX-Y.NYB) — which would otherwise
// read as a file name and 404.
func TestPagePathsOpenTheApp(t *testing.T) {
	h := newAssetHandler(assetFS("// v1"))
	for _, p := range []string{"/pano", "/pozisyonlar", "/journal/istatistik", "/journal/2026-11-05", "/grafik/BTCUSDT/15m",
		"/grafik/yahoo%3ADX-Y.NYB/1h", "/kayitli/42", "/kilavuz/demo-hesap"} {
		w := getAsset(h, p, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `type="module"`) {
			t.Fatalf("%s: %d %q", p, w.Code, w.Body.String())
		}
	}
	if w := getAsset(h, "/journal/../app.js", ""); w.Code == http.StatusOK && strings.Contains(w.Body.String(), `type="module"`) {
		t.Fatal("'..' içeren yol sayfa sayıldı")
	}
}

// TestPagePathSignedOutCarriesTheAddress: a page asked for without a session
// goes to the sign-in page with its address as next; the API and files still
// get a bare 401.
func TestPagePathSignedOutCarriesTheAddress(t *testing.T) {
	e := newAuthEnv(t)
	w := e.do("GET", "/journal/istatistik", reqOpts{})
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/login?next=%2Fjournal%2Fistatistik" {
		t.Fatalf("oturumsuz sayfa: %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := e.do("GET", "/", reqOpts{}); w.Code != http.StatusFound || w.Header().Get("Location") != "/login" {
		t.Fatalf("oturumsuz /: %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := e.do("GET", "/app.js", reqOpts{}); w.Code != http.StatusUnauthorized {
		t.Fatalf("oturumsuz app.js %d döndü", w.Code)
	}
}

// TestSafeNext: sign-in sends on only to this site's own addresses.
func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{
		"/journal/istatistik": "/journal/istatistik", "/grafik/BTCUSDT/15m?x=1": "/grafik/BTCUSDT/15m?x=1",
		"": "/", "//evil.example/x": "/", "/\\evil.example": "/", "https://evil.example": "/", "journal": "/",
	} {
		if got := safeNext(in); got != want {
			t.Fatalf("safeNext(%q) = %q, %q bekleniyordu", in, got, want)
		}
	}
}

// TestUnknownPathStillNeedsASession: opening the app at an unknown address
// asks for a session as the app's own address does.
func TestUnknownPathStillNeedsASession(t *testing.T) {
	e := newAuthEnv(t)
	if w := e.do("GET", "/home", reqOpts{}); w.Code != http.StatusFound && w.Code != http.StatusUnauthorized {
		t.Fatalf("oturumsuz /home %d döndü", w.Code)
	}
}
