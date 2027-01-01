package macapp

import (
	"path/filepath"
	"testing"
)

func TestBundlePathOf(t *testing.T) {
	for exe, want := range map[string]string{
		"/Applications/WT-TAC.app/Contents/MacOS/wt-tac": "/Applications/WT-TAC.app",
		"/usr/local/bin/wt-tac":                          "",
	} {
		if got := BundlePathOf(filepath.FromSlash(exe)); got != want {
			t.Errorf("BundlePathOf(%q) = %q, want %q", exe, got, want)
		}
	}
}
