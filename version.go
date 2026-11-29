// Package pitboardz exposes the shared product version embedded at build time.
package pitboardz

import (
	_ "embed"
	"regexp"
	"strings"
)

//go:embed VERSION
var versionFile string

// Version is the product version shared by the plugin, installer, and overlay.
var Version = readVersion()

func readVersion() string {
	version := strings.TrimSpace(versionFile)
	if !regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`).MatchString(version) {
		panic("VERSION must contain a version in X.Y.Z format")
	}
	return version
}
