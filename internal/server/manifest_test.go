package server

import (
	"encoding/json"
	"io/fs"
	"testing"

	"trader/web"
)

// TestManifestIconsShipAndArePublic: "add to home screen" reads the manifest
// and its icons without the session's cookie. An icon missing from the
// binary, or left out of publicPaths, installs the app with a blank square.
func TestManifestIconsShipAndArePublic(t *testing.T) {
	b, err := fs.ReadFile(web.Assets, "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Icons []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(b, &m); err != nil || len(m.Icons) == 0 {
		t.Fatalf("manifest okunmadı: %v", err)
	}
	paths := []string{"/manifest.json", "/icon-180.png"} // the page links the iOS one itself
	for _, ic := range m.Icons {
		paths = append(paths, ic.Src)
	}
	for _, p := range paths {
		if _, err := fs.Stat(web.Assets, p[1:]); err != nil {
			t.Errorf("%s ikili dosyada yok: %v", p, err)
		}
		if !publicPaths[p] {
			t.Errorf("%s oturumsuz açılmıyor (publicPaths)", p)
		}
	}
}
