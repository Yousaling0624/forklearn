package static

import "embed"

// Assets bundles all CSS and JS assets into the single Go binary.
//
//go:embed css js
var Assets embed.FS
