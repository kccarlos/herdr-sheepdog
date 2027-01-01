// Package web holds the static pages served by the daemon (plan §3.8,
// decision D11: vanilla JS, no build step). They are embedded into the
// binary and served by internal/web; the files under voice/ are the
// browser audio pipe (WP6) and the files under debug/ the event viewer.
package web

import "embed"

// FS contains voice/, debug/, setup/, factory/, projects/ and static/ (shared assets such as the logo),
// and error.html, the template of the page a browser gets instead of a bare error.
//
//go:embed voice debug static setup factory projects error.html
var FS embed.FS
