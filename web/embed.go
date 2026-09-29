// Package web holds the static panel assets, embedded into the binary so the
// server runs from a single file.
package web

import "embed"

// Assets contains the panel's HTML, CSS, JavaScript and the vendored chart
// library. The library ships with the binary rather than loading from a CDN, so
// the panel keeps working offline and on a machine with no outbound access.
//
//go:embed index.html login.html style.css *.js vendor/*.js
var Assets embed.FS
