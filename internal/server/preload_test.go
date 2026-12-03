package server

import (
	"os"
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
	page := string(h.pages["index.html"])
	for _, m := range []string{"a.js", "b.js", "deep.js", "side.js"} {
		if !strings.Contains(page, `<link rel="modulepreload" href="/v/`+h.version+`/`+m+`">`) {
			t.Fatalf("%s önceden yüklenmiyor:\n%s", m, page)
		}
	}
	if strings.Contains(page, "lazy.js") || strings.Contains(page, `modulepreload" href="/v/`+h.version+`/app.js"`) {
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
	if n := strings.Count(string(h.pages["index.html"]), "modulepreload"); n != len(mods) {
		t.Fatalf("sayfada %d bağlantı, %d modül", n, len(mods))
	}
}

