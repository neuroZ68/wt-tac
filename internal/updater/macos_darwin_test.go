package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func makeMacApp(t *testing.T, dir, id, body string) string {
	t.Helper()
	app := filepath.Join(dir, "WT-TAC.app")
	files := map[string]string{
		"Contents/MacOS/wt-tac": "#!/bin/sh\necho " + body + "\n",
		"Contents/Info.plist": `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>` + id + `</string><key>CFBundleExecutable</key><string>wt-tac</string></dict></plist>`,
		"Contents/Resources/data.txt": body,
	}
	for name, content := range files {
		p := filepath.Join(app, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run(t, "codesign", "--force", "--sign", "-", app)
	return app
}

func run(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", name, err, out)
	}
}

func TestInstallMacApp(t *testing.T) {
	cases := []struct {
		name, id, wantErr string
		tamper            bool
	}{
		{name: "good", id: macBundleID},
		{name: "wrong app", id: "com.example.other", wantErr: "signature check"},
		{name: "tampered", id: macBundleID, tamper: true, wantErr: "signature check"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			installDir := t.TempDir()
			app := makeMacApp(t, installDir, macBundleID, "old")
			next := makeMacApp(t, t.TempDir(), tc.id, "new")
			if tc.tamper {
				if err := os.WriteFile(filepath.Join(next, "Contents/Resources/data.txt"), []byte("evil"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			zip := filepath.Join(t.TempDir(), "update.zip")
			run(t, "ditto", "-c", "-k", "--keepParent", next, zip)

			err := installMacApp(zip, app)
			want := "new"
			if tc.wantErr != "" {
				want = "old"
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(filepath.Join(app, "Contents/Resources/data.txt")); string(got) != want {
				t.Fatalf("installed app = %q, want %q", got, want)
			}
			if left, _ := os.ReadDir(installDir); len(left) != 1 {
				t.Fatalf("leftovers next to the app: %v", left)
			}
		})
	}
}
