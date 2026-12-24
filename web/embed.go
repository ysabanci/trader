// Package web holds the static panel assets, embedded into the binary so the
// server runs from a single file.
package web

import "embed"

// Assets contains the panel's HTML, CSS, JavaScript, the vendored chart
// library and the Inter typeface. They ship with the binary rather than
// loading from a CDN, so the panel keeps working offline and on a machine with
// no outbound access. The manifest and the icons are what a phone's "add to
// home screen" reads.
//
//go:embed *.html style.css themes.css *.js lib/*.js lib/fonts/*.woff2 manifest.json icon-*.png *.webp *.jpg
var Assets embed.FS
