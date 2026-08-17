// Package web holds the static panel assets, embedded into the binary so the
// server runs from a single file.
package web

import "embed"

// Assets contains the panel's HTML, CSS and JavaScript.
//
//go:embed index.html style.css app.js
var Assets embed.FS
