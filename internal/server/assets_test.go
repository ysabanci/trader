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

// TestPagesLinkVersionedAssets: a page links its scripts and stylesheets under
// /v/<version>/, so a cache holding the files of an earlier deploy can never
// answer for this one. Ordinary links are left alone.
func TestPagesLinkVersionedAssets(t *testing.T) {
	h := newAssetHandler(assetFS("// v1"))
	w := getAsset(h, "/", "")
	body := w.Body.String()
	pre := "/v/" + h.version + "/"
	for _, want := range []string{`href="` + pre + `style.css"`, `src="` + pre + `lib/chart.js"`, `src="` + pre + `app.js"`, `href="/login"`} {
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
	w := getAsset(h, "/v/"+h.version+"/app.js", "")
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
	if c := getAsset(h, "/v/"+h.version+"/app.js", tag).Code; c != http.StatusNotModified {
		t.Fatalf("ETag eşleşince %d, 304 olmalı", c)
	}
	if c := getAsset(h, "/v/"+h.version+"/../../../etc/passwd", "").Code; c != http.StatusNotFound {
		t.Fatalf("dışarı kaçan yol %d döndü", c)
	}
}

// TestVersionFollowsContent: changing any file changes the version — that is
// the whole guarantee — and an unchanged build keeps it.
func TestVersionFollowsContent(t *testing.T) {
	a, b, c := newAssetHandler(assetFS("// v1")), newAssetHandler(assetFS("// v1")), newAssetHandler(assetFS("// v2"))
	if a.version != b.version {
		t.Fatal("aynı içerik farklı sürüm verdi")
	}
	if a.version == c.version {
		t.Fatal("değişen dosya sürümü değiştirmedi")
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
	for _, p := range []string{"/missing.js", "/v/" + h.version + "/missing", "/lib"} {
		if w := getAsset(h, p, ""); w.Code != http.StatusNotFound {
			t.Fatalf("%s: %d, 404 bekleniyordu", p, w.Code)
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
