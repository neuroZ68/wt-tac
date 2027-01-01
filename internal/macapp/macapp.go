// Package macapp holds helpers for running from a macOS .app bundle. Outside one, they report nothing.
package macapp

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// BundlePathOf returns the .app that exe runs from, or "" if it isn't inside one.
func BundlePathOf(exe string) string {
	const inner = ".app/Contents/MacOS"
	dir := filepath.ToSlash(filepath.Dir(exe))
	if !strings.HasSuffix(dir, inner) {
		return ""
	}
	return strings.TrimSuffix(dir, "/Contents/MacOS")
}

// Executable returns the running binary with symlinks resolved.
func Executable() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		return real
	}
	return exe
}

// BundlePath returns the .app this process runs from, or "".
func BundlePath() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	return BundlePathOf(Executable())
}

// SupportDir is where a bundled app keeps its own files, since writing into the bundle breaks its
// signature. It returns "" when not running from a bundle.
func SupportDir() string {
	if BundlePath() == "" {
		return ""
	}
	base, err := os.UserConfigDir() // ~/Library/Application Support
	if err != nil {
		return ""
	}
	return filepath.Join(base, "wt-tac")
}

// Synced returns the path of data the user synced into SupportDir, or "" if there is none. Data synced
// by another app version is ignored, so an update's newer bundled files aren't hidden by it.
func Synced(rel, version string) string {
	dir := SupportDir()
	if dir == "" {
		return ""
	}
	path := filepath.Join(dir, rel)
	if b, err := os.ReadFile(path + ".version"); err != nil || string(b) != version {
		return ""
	}
	return path
}

// MarkSynced records that rel in SupportDir was fully written by this app version.
func MarkSynced(rel, version string) error {
	dir := SupportDir()
	if dir == "" {
		return nil
	}
	return os.WriteFile(filepath.Join(dir, rel)+".version", []byte(version), 0o644)
}

func lanMarker() string {
	if dir := SupportDir(); dir != "" {
		return filepath.Join(dir, "allow-lan")
	}
	return ""
}

// LANAllowed reports whether the user turned on phone/iPad access from the app menu.
func LANAllowed() bool {
	p := lanMarker()
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// SetLANAllowed saves the phone/iPad access choice for the next launch.
func SetLANAllowed(on bool) error {
	p := lanMarker()
	if p == "" {
		return os.ErrNotExist
	}
	if !on {
		return os.Remove(p)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, nil, 0o644)
}

// RelaunchAfterExit opens app once this process has exited, so the new copy can take over its port.
func RelaunchAfterExit(app string, args ...string) error {
	const script = `pid=$1; app=$2; shift 2
i=0; while kill -0 "$pid" 2>/dev/null && [ $i -lt 150 ]; do sleep 0.2; i=$((i+1)); done
exec /usr/bin/open -n "$app" --args "$@"`
	argv := append([]string{"-c", script, "sh", strconv.Itoa(os.Getpid()), app}, args...)
	return exec.Command("/bin/sh", argv...).Start()
}
