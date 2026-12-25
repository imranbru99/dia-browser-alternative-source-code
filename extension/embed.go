// Package extension carries the browser extension, so that the server can offer it as a download.
package extension

import "embed"

// FS holds the files that Chrome loads.
//
//go:embed manifest.json *.js *.html *.css icons
var FS embed.FS
