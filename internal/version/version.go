// Package version holds the InTerm release version (BL-009). Release builds stamp it with
//
//	go build -ldflags "-X interm/internal/version.Version=1.1.0" ...
//
// (scripts/release.ps1, scripts/dev.ps1 promote). Unstamped builds report "dev".
package version

import "strings"

// Version is the SemVer release version, without a leading "v".
var Version = "dev"

// String returns the version for display: "v1.1.0", or "dev" for unstamped builds.
func String() string {
	v := strings.TrimSpace(Version)
	if v == "" || v == "dev" {
		return "dev"
	}
	return "v" + strings.TrimPrefix(v, "v")
}
