package web

import (
	"io/fs"
	"regexp"
	"testing"
)

// TestStyleSheetFilesAreEmbedded: every file style.css asks for is in the
// binary. A typeface left out of the embed pattern is not an error anywhere:
// the page silently falls back to the system face.
func TestStyleSheetFilesAreEmbedded(t *testing.T) {
	css, err := fs.ReadFile(Assets, "style.css")
	if err != nil {
		t.Fatal(err)
	}
	refs := regexp.MustCompile(`url\(([^)"']+)\)`).FindAllStringSubmatch(string(css), -1)
	if len(refs) < 2 {
		t.Fatalf("style.css'te beklenen url() yok: %d", len(refs))
	}
	for _, m := range refs {
		if _, err := fs.Stat(Assets, m[1]); err != nil {
			t.Errorf("style.css %s istiyor ama gömülü değil: %v", m[1], err)
		}
	}
}
