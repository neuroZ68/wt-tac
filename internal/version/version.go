package version

import "strings"

var (
	// Version is the semantic version of this WT-TAC build (overridden via -ldflags in release builds).
	Version = "1.2.0"
	// Commit is the short git commit SHA (optional, injected at build time).
	Commit = "dev"
	// BuildDate is the UTC RFC3339 build timestamp (optional, injected at build time).
	BuildDate = ""
)

const (
	// GitHubRepo is the canonical GitHub repository used for release checks and auto-updates.
	GitHubRepo = "neuroZ68/wt-tac"
	// AppName is the human-readable desktop software title.
	AppName = "WT-TAC"
	// WindowTitle is the default native desktop window title.
	WindowTitle = "WT-TAC · War Thunder Tactical Map & 3D Replay Studio"
)

// CleanVersion strips any leading "v" prefix from Version.
func CleanVersion() string {
	return strings.TrimPrefix(strings.TrimSpace(Version), "v")
}
