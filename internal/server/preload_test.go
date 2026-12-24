package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// TestPagePreloadsItsModules: the page lists every module its entry point
// imports, however deep and however the import is written, so the browser
// asks for them side by side; a module loaded on demand (import()) is not.
func TestPagePreloadsItsModules(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<html><head><title>x</title></head><body><script src="/app.js" type="module"></script></body></html>`)},
		"app.js":     &fstest.MapFile{Data: []byte("import { a } from \"./a.js\";\nimport {\n  b,\n  c,\n} from './b.js';\nconst g = () => import(\"./lazy.js\");\n")},
		"a.js":       &fstest.MapFile{Data: []byte("export * from \"./deep.js\";\nexport const a = 1;\n")},
		"b.js":       &fstest.MapFile{Data: []byte("import \"./side.js\";\nexport const b = 1, c = 2;\n")},
		"deep.js":    &fstest.MapFile{Data: []byte("import { a } from \"./a.js\"; // a cycle back\nexport const d = 1;\n")},
		"side.js":    &fstest.MapFile{Data: []byte("window.x = 1;\n")},
		"lazy.js":    &fstest.MapFile{Data: []byte("export const l = 1;\n")},
	}
	h := newAssetHandler(fsys)
	page := string(h.files["index.html"])
	for _, m := range []string{"a.js", "b.js", "deep.js", "side.js"} {
		if !strings.Contains(page, `<link rel="modulepreload" href="/v/`+h.ver[m]+`/`+m+`">`) {
			t.Fatalf("%s önceden yüklenmiyor:\n%s", m, page)
		}
	}
	if strings.Contains(page, `modulepreload" href="/v/`+h.ver["lazy.js"]+`/lazy.js"`) || strings.Contains(page, `modulepreload" href="/v/`+h.ver["app.js"]+`/app.js"`) {
		t.Fatalf("gerektiğinde yüklenen modül ya da giriş listede:\n%s", page)
	}
	if strings.Index(page, "modulepreload") > strings.Index(page, "</head>") {
		t.Fatal("liste head'in içinde değil")
	}
}

// TestPanelPreloadsItsChain: on the real panel, the chain from app.js is
// listed (the chart and the shared core among it) and the guide, loaded when
// it is opened, is not.
func TestPanelPreloadsItsChain(t *testing.T) {
	h := newAssetHandler(os.DirFS("../../web"))
	mods := h.moduleGraph("app.js")
	has := map[string]bool{}
	for _, m := range mods {
		has[m] = true
	}
	if len(mods) < 20 || !has["core.js"] || !has["chart.js"] || !has["book.js"] || has["guide.js"] || has["guidetext.js"] {
		t.Fatalf("%d modül: %v", len(mods), mods)
	}
	if n := strings.Count(string(h.files["index.html"]), "modulepreload"); n != len(mods) {
		t.Fatalf("sayfada %d bağlantı, %d modül", n, len(mods))
	}
}

// TestModulesFindEachOtherThroughTheMap: served modules name their siblings
// "@/x.js" (dynamic imports too), the page maps each name to that file's own
// versioned address, the policy allows exactly that inline map, and the
// stylesheet's typeface is linked by its version.
func TestModulesFindEachOtherThroughTheMap(t *testing.T) {
	h := newAssetHandler(fstest.MapFS{
		"index.html":        &fstest.MapFile{Data: []byte(`<html><head><link rel="stylesheet" href="/style.css"></head><body><script src="/app.js" type="module"></script></body></html>`)},
		"app.js":            &fstest.MapFile{Data: []byte("import { a } from \"./a.js\";\nconst g = () => import(\"./lazy.js\");\n")},
		"a.js":              &fstest.MapFile{Data: []byte("export const a = 1;\n")},
		"lazy.js":           &fstest.MapFile{Data: []byte("export const l = 1;\n")},
		"style.css":         &fstest.MapFile{Data: []byte("@font-face { src: url(lib/fonts/x.woff2) format(\"woff2\"); }")},
		"lib/fonts/x.woff2": &fstest.MapFile{Data: []byte("wOF2")},
	})
	app := string(h.files["app.js"])
	if !strings.Contains(app, `from "@/a.js"`) || !strings.Contains(app, `import("@/lazy.js")`) || strings.Contains(app, "./") {
		t.Fatalf("adlar çevrilmedi: %s", app)
	}
	page := string(h.files["index.html"])
	m := regexp.MustCompile(`<script type="importmap">(.*?)</script>`).FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("import map yok: %s", page)
	}
	var im struct{ Imports map[string]string }
	if err := json.Unmarshal([]byte(m[1]), &im); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"app.js", "a.js", "lazy.js"} {
		if im.Imports["@/"+n] != "/v/"+h.ver[n]+"/"+n {
			t.Fatalf("%s eşlemesi %q", n, im.Imports["@/"+n])
		}
	}
	if strings.Index(page, "importmap") > strings.Index(page, "modulepreload") {
		t.Fatal("import map ön yüklemeden sonra")
	}
	sum := sha256.Sum256([]byte(m[1]))
	w := getAsset(h, "/", "")
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'") {
		t.Fatalf("politika haritaya izin vermiyor: %s", w.Header().Get("Content-Security-Policy"))
	}
	if css := string(h.files["style.css"]); !strings.Contains(css, "url(/v/"+h.ver["lib/fonts/x.woff2"]+"/lib/fonts/x.woff2)") {
		t.Fatalf("yazı tipi sürümsüz: %s", css)
	}
}

// TestMinifiedPanelKeepsItsChain: minified, the panel's files shrink, keep
// their "@/" names, and the page preloads exactly what it did before; no
// file falls back to being served as written.
func TestMinifiedPanelKeepsItsChain(t *testing.T) {
	var logged bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(prev) })
	plain, small := buildAssets(os.DirFS("../../web"), false, nil), buildAssets(os.DirFS("../../web"), true, nil)
	if strings.Contains(logged.String(), "küçültülemedi") {
		t.Fatalf("küçültülemeyen dosya: %s", logged.String())
	}
	if a, b := strings.Join(plain.moduleGraph("app.js"), ","), strings.Join(small.moduleGraph("app.js"), ","); a != b || a == "" {
		t.Fatalf("zincir değişti:\n%s\n%s", a, b)
	}
	var before, after int
	for n, b := range plain.files {
		if strings.HasSuffix(n, ".js") && !strings.Contains(n, "/") || n == "style.css" {
			before, after = before+len(b), after+len(small.files[n])
		}
	}
	if after > before*3/4 {
		t.Fatalf("küçülmedi: %d → %d", before, after)
	}
	if app := string(small.files["app.js"]); !strings.Contains(app, `"@/core.js"`) {
		t.Fatal("@/ adları kayboldu")
	}
	if small.files["lib/lightweight-charts.js"] == nil || !bytes.Equal(small.files["lib/lightweight-charts.js"], plain.files["lib/lightweight-charts.js"]) {
		t.Fatal("lib/ dokunuldu")
	}
}
