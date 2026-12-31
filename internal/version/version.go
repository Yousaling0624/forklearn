// Package version exposes the ForkLearn application version.
//
// The value is shared by the desktop entry point (main.go) and the headless
// Web server (internal/web/server.go). CI overrides it at link time with
//
//	MYGO_LDFLAGS="-X forklearn/internal/version.Version=0.1.2"
//
// so release builds report the exact published version without committing a
// version bump back to main. Keep the default in sync with mygo.json for local
// development builds.
package version

// Version is the application version in X.Y.Z form.
var Version = "0.1.1"
