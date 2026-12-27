package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/tdewolff/minify/v2"
	"github.com/tdewolff/minify/v2/css"
	"github.com/tdewolff/minify/v2/js"

	"trader/internal/lang"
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
// browser kept a script from before a deploy and ran it against the new page.
// So the pages link every file as /v/<version>/<name>, the version a digest of
// that file alone: the address changes exactly when the file does, and it can
// be kept for good. A deploy that changes one module costs a returning browser
// that module, not the whole panel (it used to be one version for every file,
// so any change sent all of them again).
//
// Modules import each other by name — import … from "./core.js" — and a
// relative name resolves against the importing file's address, which now has
// its own version in it. So the served modules name their siblings "@/core.js"
// instead, and each page carries an import map from those names to the
// versioned addresses.
type assetHandler struct {
	files map[string][]byte   // every file as served: modules renamed, links versioned
	etags map[string]string   // a digest of each, quoted
	ver   map[string]string   // the version in a file's address: its digest, short
	gz    map[string][]byte   // each file gzipped once, at the best level, when that saves anything
	csp   map[string]string   // a page's policy, allowing its own import map
	deps  map[string][]string // the modules each module imports, read before minifying
}

// assetLink is an absolute script or stylesheet link in a page.
var assetLink = regexp.MustCompile(`(src|href)="/([A-Za-z0-9_./-]+\.(?:js|css))"`)

// siblingSpecifier is how a module names a sibling — in a static import or
// export, a side-effect import or an import() — which is rewritten to the
// import map's "@/" name.
var siblingSpecifier = regexp.MustCompile(`(\bfrom\s*|\bimport\s*\(\s*|\bimport\s+)(["'])\./([A-Za-z0-9_-]+\.js)(["'])`)

// cssURL is a relative url() in the stylesheet (the typefaces).
var cssURL = regexp.MustCompile(`url\(([A-Za-z0-9_./-]+\.(?:woff2|woff|png|svg))\)`)

// newAssetHandler serves the files as written (tests read them back).
func newAssetHandler(fsys fs.FS) *assetHandler { return buildAssets(fsys, false, nil) }

// buildAssets reads and rewrites every file once; with small it also
// minifies the panel's own scripts and stylesheet — comments and spaces, a
// third of what a first visit downloads, gzipped. The libraries under lib/
// come minified already and are left alone; a file the minifier cannot read
// is served as written. With a dictionary the scripts and pages are put into
// its language first (package lang).
func buildAssets(fsys fs.FS, small bool, d *lang.Dict) *assetHandler {
	h := &assetHandler{files: map[string][]byte{}, etags: map[string]string{}, ver: map[string]string{},
		gz: map[string][]byte{}, csp: map[string]string{}, deps: map[string][]string{}}
	var mini *minify.M
	if small {
		mini = minify.New()
		mini.AddFunc("text/javascript", js.Minify)
		mini.AddFunc("text/css", css.Minify)
	}
	shrink := func(name, kind string) {
		if mini == nil || strings.Contains(name, "/") {
			return
		}
		out, err := mini.Bytes(kind, h.files[name])
		if err != nil {
			log.Printf("assets: %s küçültülemedi, olduğu gibi sunuluyor: %v", name, err)
			return
		}
		h.files[name] = out
	}
	fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if b, err := fs.ReadFile(fsys, p); err == nil {
			h.files[p] = b
		}
		return nil
	})
	// A picture with words in it has one for English beside it, front.en.webp for
	// front.webp: that set shows it under the picture's own name.
	for n, b := range h.files {
		if name := strings.Replace(n, ".en.", ".", 1); name != n {
			if d != nil {
				h.files[name] = b
			}
			delete(h.files, n)
		}
	}
	names := make([]string, 0, len(h.files))
	for n := range h.files {
		names = append(names, n)
	}
	sort.Strings(names)

	// In dependency order: modules and binaries stand alone, the stylesheet
	// names the typefaces' versions, the pages name everyone's.
	for _, n := range names {
		if strings.HasSuffix(n, ".js") && !strings.Contains(n, "/") {
			h.files[n] = d.Script(n, h.files[n])
			h.files[n] = siblingSpecifier.ReplaceAll(h.files[n], []byte(`$1$2@/$3$4`))
			// Read while each import still has its own line: minified, they
			// run together.
			for _, m := range moduleImport.FindAllSubmatch(h.files[n], -1) {
				h.deps[n] = append(h.deps[n], string(m[1]))
			}
			shrink(n, "text/javascript")
		}
		if !strings.HasSuffix(n, ".css") && !strings.HasSuffix(n, ".html") {
			h.seal(n)
		}
	}
	for _, n := range names {
		if strings.HasSuffix(n, ".css") {
			dir := path.Dir(n)
			h.files[n] = d.Style(n, h.files[n])
			h.files[n] = cssURL.ReplaceAllFunc(h.files[n], func(m []byte) []byte {
				ref := path.Join(dir, string(cssURL.FindSubmatch(m)[1]))
				if v, ok := h.ver[ref]; ok {
					return []byte("url(/v/" + v + "/" + ref + ")")
				}
				return m
			})
			shrink(n, "text/css")
			h.seal(n)
		}
	}
	for _, n := range names {
		if strings.HasSuffix(n, ".html") {
			h.files[n] = d.Page(n, h.files[n])
			h.page(n)
			h.seal(n)
		}
	}
	h.compressAll(names)
	return h
}

// seal records a file's digest and the version its address carries.
func (h *assetHandler) seal(name string) {
	h.etags[name] = digest(h.files[name])
	h.ver[name] = strings.Trim(h.etags[name], `"`)
}

// page points a page's links at their versions and, when its module entry
// imports anything, gives it the import map and lists every module the entry
// needs, however deep (modulepreload). A browser only learns of a module's
// imports once it has the module: the panel's chain is eight deep, eight
// round trips on a cold load — most of a second on a phone. Told every file at
// once, it asks for them side by side.
func (h *assetHandler) page(name string) {
	b := assetLink.ReplaceAllFunc(h.files[name], func(m []byte) []byte {
		sm := assetLink.FindSubmatch(m)
		ref := string(sm[2])
		if v, ok := h.ver[ref]; ok {
			return []byte(string(sm[1]) + `="/v/` + v + `/` + ref + `"`)
		}
		return m
	})
	h.files[name] = b
	m := pageModule.FindSubmatch(b)
	if m == nil {
		return
	}
	entry := string(m[1]) + string(m[2])
	graph := h.moduleGraph(entry)
	if len(graph) == 0 {
		return
	}
	imports := map[string]string{}
	for n := range h.files {
		if strings.HasSuffix(n, ".js") && !strings.Contains(n, "/") {
			imports["@/"+n] = "/v/" + h.ver[n] + "/" + n
		}
	}
	js, _ := json.Marshal(map[string]any{"imports": imports})
	var head bytes.Buffer
	// The map must come before anything that loads a module.
	head.WriteString(`<script type="importmap">` + string(js) + "</script>\n")
	for _, mod := range graph {
		head.WriteString(`<link rel="modulepreload" href="/v/` + h.ver[mod] + `/` + mod + `">` + "\n")
	}
	if i := bytes.Index(b, []byte("</head>")); i >= 0 {
		b = append(b[:i:i], append(head.Bytes(), b[i:]...)...)
	}
	h.files[name] = b
	// An inline script, which the policy only allows by its digest.
	sum := sha256.Sum256(js)
	h.csp[name] = strings.Replace(contentSecurityPolicy, "script-src 'self'",
		"script-src 'self' 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'", 1)
}

// compressAll gzips every file that gains from it, once. The assets never
// change while the service runs, so compressing them on each request (as the
// API's answers must be) would spend the server's time on the same bytes over
// and over, and at a lighter level than this.
func (h *assetHandler) compressAll(names []string) {
	for _, n := range names {
		b := h.files[n]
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
	"pozisyonlar": true, "journal": true, "profil": true, "gorunum": true, "kilavuz": true,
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
	if _, ok := h.files[name]; !ok && fs.ValidPath(name) && !strings.Contains(r.URL.Path, "..") &&
		!strings.HasPrefix(r.URL.Path, "/v/") && !strings.Contains(path.Base(name), ".") && !h.isDir(name) {
		log.Printf("assets: bilinmeyen yol %s, uygulama açıldı", r.URL.Path)
		name = "index.html"
	}

	b, ok := h.files[name]
	if !ok || strings.Contains(r.URL.Path, "..") {
		// A missing file is worth knowing about: the access log only covers
		// the API.
		log.Printf("assets: %s bulunamadı", r.URL.Path)
		http.NotFound(w, r)
		return
	}
	if p, ok := h.csp[name]; ok {
		w.Header().Set("Content-Security-Policy", p)
	}
	content, gzipped := bytes.NewReader(b), false
	if z, ok := h.gz[name]; ok && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		content, gzipped = bytes.NewReader(z), true
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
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
	case version != "" && version == h.ver[name] && !strings.HasSuffix(name, ".html"):
		// The address changes whenever the content does, so this one can be
		// kept for good. Private: shared caches — Cloudflare's — keep none of
		// it, as most of these files are only for a signed-in browser.
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	case w.Header().Get("Cache-Control") == "":
		// Pages, unversioned addresses, and a page from before a deploy asking
		// for an old version (it gets today's file, and must not keep it).
		w.Header().Set("Cache-Control", "no-cache")
	}
	// A zero modtime tells ServeContent to skip Last-Modified entirely, which is
	// what we want: the ETag is the authority.
	http.ServeContent(w, r, name, time.Time{}, content)
}

// isDir reports whether name is a folder of the panel (lib): an address that
// is a folder stays a 404 rather than opening the app.
func (h *assetHandler) isDir(name string) bool {
	for n := range h.files {
		if strings.HasPrefix(n, name+"/") {
			return true
		}
	}
	return false
}

// moduleImport is a static import or re-export of a sibling module, as the
// served files name it: import … from "@/x.js", export … from "@/x.js",
// import "@/x.js" (or "./x.js", before the rename). A dynamic import() is
// left out on purpose: it loads when it is used.
var moduleImport = regexp.MustCompile(`(?m)^\s*(?:import|export)\s+(?:[^"';]*?\s+from\s+)?["'](?:\./|@/)([A-Za-z0-9_-]+\.js)["']`)

// pageModule is a page's module entry point: <script type="module" src="…">.
var pageModule = regexp.MustCompile(`<script[^>]*\ssrc="/v/[0-9a-f]+/([A-Za-z0-9_-]+\.js)"[^>]*type="module"|<script[^>]*type="module"[^>]*\ssrc="/v/[0-9a-f]+/([A-Za-z0-9_-]+\.js)"`)

// moduleGraph is every module entry statically imports, entry excluded, in
// a stable order.
func (h *assetHandler) moduleGraph(entry string) []string {
	seen := map[string]bool{entry: true}
	queue := []string{entry}
	var out []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, name := range h.deps[cur] {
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
