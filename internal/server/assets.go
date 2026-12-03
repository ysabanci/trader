package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// assetHandler serves the embedded panel.
//
// http.FileServer is not enough here: files inside an embed.FS have a zero
// modification time, so it sends no Last-Modified, no ETag and no Cache-Control
// at all. Hashing the contents once at startup gives every asset a strong
// ETag, and "no-cache" asks the browser to revalidate rather than guess.
//
// That request is not always honoured. Cloudflare, in front of the panel,
// replaces a short Cache-Control with its own browser TTL — four hours — so a
// browser kept a script from before a deploy and ran it against the new page:
// the new "?" button was there and did nothing. So the pages no longer link
// /app.js but /v/<version>/app.js, where the version is a digest of every
// asset. A deploy that changes anything changes every address, no cache
// anywhere has the new one, and the modules a page imports — all relative —
// come from the same version as the page.
type assetHandler struct {
	fsys    fs.FS
	etags   map[string]string
	version string            // digest of every asset; part of every address a page links
	pages   map[string][]byte // the HTML files, their asset links pointed at the version
	gz      map[string][]byte // each file gzipped once, at the best level, when that saves anything
}

// assetLink is an absolute script or stylesheet link in a page.
var assetLink = regexp.MustCompile(`(src|href)="/([A-Za-z0-9_./-]+\.(?:js|css))"`)

func newAssetHandler(fsys fs.FS) *assetHandler {
	h := &assetHandler{fsys: fsys, etags: map[string]string{}, pages: map[string][]byte{}, gz: map[string][]byte{}}
	fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil
		}
		h.etags[p] = digest(b)
		return nil
	})

	names := make([]string, 0, len(h.etags))
	for n := range h.etags {
		names = append(names, n)
	}
	sort.Strings(names)
	all := sha256.New()
	for _, n := range names {
		io.WriteString(all, n+" "+h.etags[n]+"\n")
	}
	h.version = hex.EncodeToString(all.Sum(nil))[:12]

	for _, n := range names {
		if !strings.HasSuffix(n, ".html") {
			continue
		}
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			continue
		}
		page := assetLink.ReplaceAll(b, []byte(`$1="/v/`+h.version+`/$2"`))
		page = h.preload(page)
		h.pages[n] = page
		h.etags[n] = digest(page)
	}
	h.compressAll(names)
	return h
}

// compressAll gzips every file that gains from it, once. The assets never
// change while the service runs, so compressing them on each request (as the
// API's answers must be) would spend the server's time on the same bytes over
// and over, and at a lighter level than this.
func (h *assetHandler) compressAll(names []string) {
	for _, n := range names {
		b, ok := h.pages[n]
		if !ok {
			var err error
			if b, err = fs.ReadFile(h.fsys, n); err != nil {
				continue
			}
		}
		if len(b) < gzipMinSize || !shouldCompress(mime.TypeByExtension(path.Ext(n))) {
			continue
		}
		var out bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
		zw.Write(b)
		zw.Close()
		if out.Len() < len(b) {
			h.gz[n] = out.Bytes()
		}
	}
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:12]) + `"`
}

// splitVersion takes /v/<version>/<name> apart. Any other path is a name with
// no version.
func splitVersion(p string) (name, version string) {
	p = path.Clean(p)
	if rest, ok := strings.CutPrefix(p, "/v/"); ok {
		if i := strings.IndexByte(rest, '/'); i > 0 {
			return rest[i+1:], rest[:i]
		}
	}
	return strings.TrimPrefix(p, "/"), ""
}

// unversioned is the path an asset address stands for, so that checks keyed by
// path (which files the sign-in page may load without a session) treat
// /v/<version>/login.js as /login.js.
func unversioned(p string) string {
	if name, v := splitVersion(p); v != "" {
		return "/" + name
	}
	return p
}

// pageRoots are the app's own addresses: /journal/istatistik,
// /grafik/BTCUSDT/15m. Everything under one of them is a page of the app
// (index.html), whatever it looks like — a symbol may hold a dot (DX-Y.NYB)
// that would otherwise read as a file name.
var pageRoots = map[string]bool{
	"pano": true, "haberler": true, "grafik": true, "chartgo": true, "kayitli": true,
	"journal": true, "profil": true, "kilavuz": true,
}

// isPage reports whether an address is one of the app's pages.
func isPage(p string) bool {
	first, _, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/")
	return pageRoots[first]
}

func (h *assetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, version := splitVersion(r.URL.Path)
	if name == "" || name == "." || (version == "" && isPage(r.URL.Path) && !strings.Contains(r.URL.Path, "..")) {
		name = "index.html"
	}

	// The site is one page: an address without a file extension that names no
	// file — an old bookmark, a page refreshed after something changed its
	// address — opens the app rather than a bare "404 page not found".
	// A path that is not a clean name (one climbing out with "..") stays a 404.
	if _, ok := h.pages[name]; !ok && fs.ValidPath(name) && !strings.Contains(r.URL.Path, "..") &&
		!strings.HasPrefix(r.URL.Path, "/v/") && !strings.Contains(path.Base(name), ".") {
		if _, err := fs.Stat(h.fsys, name); err != nil {
			log.Printf("assets: bilinmeyen yol %s, uygulama açıldı", r.URL.Path)
			name = "index.html"
		}
	}

	var content io.ReadSeeker
	gzipped := false
	if z, ok := h.gz[name]; ok && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		content, gzipped = bytes.NewReader(z), true
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
	} else if page, ok := h.pages[name]; ok {
		content = bytes.NewReader(page)
	} else {
		f, err := h.fsys.Open(name)
		if err != nil {
			// A missing file is worth knowing about: the access log only
			// covers the API.
			log.Printf("assets: %s bulunamadı", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		rs, ok := f.(io.ReadSeeker)
		if !ok {
			http.Error(w, "varlık okunamadı", http.StatusInternalServerError)
			return
		}
		content = rs
	}

	if tag := h.etags[name]; tag != "" {
		// The bytes on the wire differ by encoding, and so must their tag.
		if gzipped {
			w.Header().Set("ETag", "W/"+tag)
		} else {
			w.Header().Set("ETag", tag)
		}
		if match := r.Header.Get("If-None-Match"); match != "" && strings.Contains(match, tag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	switch {
	case version != "" && version == h.version:
		// The address changes whenever the content does, so this one can be
		// kept for good. Private: shared caches — Cloudflare's — keep none of
		// it, as most of these files are only for a signed-in browser.
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	case w.Header().Get("Cache-Control") == "":
		// Pages, unversioned addresses, and a page from before a deploy asking
		// for its old version (it gets today's file, and must not keep it).
		w.Header().Set("Cache-Control", "no-cache")
	}
	// A zero modtime tells ServeContent to skip Last-Modified entirely, which is
	// what we want: the ETag is the authority.
	http.ServeContent(w, r, name, time.Time{}, content)
}

// moduleImport is a static import or re-export of a sibling module:
// import … from "./x.js", export … from "./x.js", import "./x.js".
// A dynamic import("./x.js") is left out on purpose: it loads when it is used.
var moduleImport = regexp.MustCompile(`(?m)^\s*(?:import|export)\s+(?:[^"';]*?\s+from\s+)?["']\./([A-Za-z0-9_-]+\.js)["']`)

// pageModule is a page's module entry point: <script type="module" src="…">.
var pageModule = regexp.MustCompile(`<script[^>]*\ssrc="/v/[0-9a-f]+/([A-Za-z0-9_-]+\.js)"[^>]*type="module"|<script[^>]*type="module"[^>]*\ssrc="/v/[0-9a-f]+/([A-Za-z0-9_-]+\.js)"`)

// preload lists, in a page's head, every module its entry point imports,
// however deep. A browser only learns of a module's imports once it has the
// module: the panel's chain is eight deep, eight round trips on a cold load
// — most of a second on a phone. Told every file at once, it asks for them
// side by side.
func (h *assetHandler) preload(page []byte) []byte {
	m := pageModule.FindSubmatch(page)
	if m == nil {
		return page
	}
	entry := string(m[1]) + string(m[2])
	var links bytes.Buffer
	for _, mod := range h.moduleGraph(entry) {
		links.WriteString(`<link rel="modulepreload" href="/v/` + h.version + `/` + mod + `">` + "\n")
	}
	if links.Len() == 0 {
		return page
	}
	return bytes.Replace(page, []byte("</head>"), append(links.Bytes(), []byte("</head>")...), 1)
}

// moduleGraph is every module entry statically imports, entry excluded, in
// a stable order.
func (h *assetHandler) moduleGraph(entry string) []string {
	seen := map[string]bool{entry: true}
	queue := []string{entry}
	var out []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		b, err := fs.ReadFile(h.fsys, cur)
		if err != nil {
			continue
		}
		for _, m := range moduleImport.FindAllSubmatch(b, -1) {
			name := string(m[1])
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
				queue = append(queue, name)
			}
		}
	}
	sort.Strings(out)
	return out
}
