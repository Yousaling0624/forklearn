// Package resources holds ForkLearn's embedded static assets shared by the
// desktop shell and the native UI.
package resources

import _ "embed"

// IconPNG is the ForkLearn application icon (1024x1024 PNG). It is used both
// for the native window/taskbar icon and for the in-app top bar brand mark.
//
//go:embed icon.png
var IconPNG []byte
