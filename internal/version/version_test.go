package version

import (
	"regexp"
	"testing"
)

func TestVersionIsSemver(t *testing.T) {
	pattern := regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	if !pattern.MatchString(Version) {
		t.Fatalf("Version = %q, want X.Y.Z semver", Version)
	}
}
