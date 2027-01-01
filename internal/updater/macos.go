package updater

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const macBundleID = "com.github.wttac.wt-tac"

// installMacApp replaces app with the WT-TAC.app inside zipPath. Everything is unpacked and checked
// next to the current app first, so a bad download never touches it.
func installMacApp(zipPath, app string) error {
	stage, err := os.MkdirTemp(filepath.Dir(app), ".wt-tac-update-*")
	if err != nil {
		return err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
	}()

	if out, err := exec.Command("/usr/bin/ditto", "-x", "-k", zipPath, stage).CombinedOutput(); err != nil {
		return fmt.Errorf("cannot unpack update: %s", strings.TrimSpace(string(out)))
	}
	fresh := filepath.Join(stage, "WT-TAC.app")
	if st, err := os.Stat(filepath.Join(fresh, "Contents", "MacOS", "wt-tac")); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("update does not contain WT-TAC.app")
	}
	if out, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict",
		"-R", fmt.Sprintf("=identifier %q", macBundleID), fresh).CombinedOutput(); err != nil {
		return fmt.Errorf("update failed its signature check: %s", strings.TrimSpace(string(out)))
	}

	old := filepath.Join(stage, "previous.app")
	if err := os.Rename(app, old); err != nil {
		return fmt.Errorf("cannot replace %s: %w", app, err)
	}
	if err := os.Rename(fresh, app); err != nil {
		if rErr := os.Rename(old, app); rErr != nil {
			keepStage = true
			return fmt.Errorf("cannot install update (%v) or restore the previous app (%w); it is saved at %s", err, rErr, old)
		}
		return fmt.Errorf("cannot install update: %w", err)
	}
	return nil
}
