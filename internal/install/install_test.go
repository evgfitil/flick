package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testOptions returns Options pointing HOME at a temp dir with a fixed binary
// path, capturing stdout/stderr for assertions.
func testOptions(t *testing.T, home string) (Options, *strings.Builder, *strings.Builder) {
	t.Helper()
	var out, errOut strings.Builder
	o := Options{
		Getenv: func(k string) string {
			if k == "HOME" {
				return home
			}
			return ""
		},
		Executable: func() (string, error) { return testBin, nil },
		Stdout:     &out,
		Stderr:     &errOut,
	}
	return o, &out, &errOut
}

// settingsFile returns the resolved settings.json path under home.
func settingsFile(home string) string {
	return filepath.Join(home, ".claude", "settings.json")
}

// backupCount counts settings.json.bak-* siblings in the .claude dir.
func backupCount(t *testing.T, home string) int {
	t.Helper()
	matches, err := filepath.Glob(settingsFile(home) + ".bak-*")
	if err != nil {
		t.Fatalf("glob backups: %v", err)
	}
	return len(matches)
}

func TestInstallCreatesHooksFromMissingFile(t *testing.T) {
	home := t.TempDir()
	o, _, _ := testOptions(t, home)

	if err := Install(o); err != nil {
		t.Fatalf("Install: %v", err)
	}

	data, err := os.ReadFile(settingsFile(home))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	for _, ev := range flickEvents {
		if n := len(flickGroups(t, data, ev.name)); n != 1 {
			t.Errorf("event %s: got %d flick groups, want 1", ev.name, n)
		}
	}
	// No prior file existed, so no backup should be written.
	if n := backupCount(t, home); n != 0 {
		t.Errorf("got %d backups, want 0 (no prior file)", n)
	}
}

func TestInstallIsIdempotent(t *testing.T) {
	home := t.TempDir()
	o, _, _ := testOptions(t, home)

	if err := Install(o); err != nil {
		t.Fatalf("first Install: %v", err)
	}
	first, err := os.ReadFile(settingsFile(home))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}

	if err := Install(o); err != nil {
		t.Fatalf("second Install: %v", err)
	}
	second, err := os.ReadFile(settingsFile(home))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}

	if string(first) != string(second) {
		t.Errorf("install not idempotent:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

func TestInstallBacksUpExistingFile(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	prior := []byte(`{"model":"claude-opus-4-8"}`)
	if err := os.WriteFile(settingsFile(home), prior, 0o644); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	o, _, _ := testOptions(t, home)
	if err := Install(o); err != nil {
		t.Fatalf("Install: %v", err)
	}

	if n := backupCount(t, home); n != 1 {
		t.Fatalf("got %d backups, want 1", n)
	}
	matches, _ := filepath.Glob(settingsFile(home) + ".bak-*")
	got, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(got) != string(prior) {
		t.Errorf("backup content = %s, want %s", got, prior)
	}
	// The unrelated key survives into the updated file.
	updated, err := os.ReadFile(settingsFile(home))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !strings.Contains(string(updated), "claude-opus-4-8") {
		t.Error("unrelated key was dropped")
	}
}

func TestInstallPreservesFileMode(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// Seed a restrictive mode; rewriting must not widen it to the 0o644 default.
	if err := os.WriteFile(settingsFile(home), []byte(`{"model":"x"}`), 0o600); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	o, _, _ := testOptions(t, home)
	if err := Install(o); err != nil {
		t.Fatalf("Install: %v", err)
	}

	info, err := os.Stat(settingsFile(home))
	if err != nil {
		t.Fatalf("stat settings: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("file mode = %o, want 600 (existing mode must be preserved)", got)
	}

	// The backup of a restricted file must not widen its permissions.
	matches, _ := filepath.Glob(settingsFile(home) + ".bak-*")
	if len(matches) != 1 {
		t.Fatalf("got %d backups, want 1", len(matches))
	}
	bakInfo, err := os.Stat(matches[0])
	if err != nil {
		t.Fatalf("stat backup: %v", err)
	}
	if got := bakInfo.Mode().Perm(); got != 0o600 {
		t.Errorf("backup mode = %o, want 600 (source mode must be preserved)", got)
	}
}

func TestInstallDryRunWritesNothing(t *testing.T) {
	home := t.TempDir()
	o, out, _ := testOptions(t, home)
	o.DryRun = true

	if err := Install(o); err != nil {
		t.Fatalf("Install dry-run: %v", err)
	}

	if _, err := os.Stat(settingsFile(home)); !os.IsNotExist(err) {
		t.Errorf("dry-run created settings file: err=%v", err)
	}
	if n := backupCount(t, home); n != 0 {
		t.Errorf("dry-run wrote %d backups, want 0", n)
	}
	if !strings.Contains(out.String(), "dry-run") {
		t.Errorf("dry-run output missing marker: %q", out.String())
	}
	if !strings.Contains(out.String(), "UserPromptSubmit") {
		t.Errorf("dry-run output missing resulting settings: %q", out.String())
	}
	// Dry-run output is limited to the settings preview; Kitty guidance (live,
	// environment-dependent) must not leak into it.
	if strings.Contains(out.String(), "kitty.conf") {
		t.Errorf("dry-run output should not include Kitty guidance: %q", out.String())
	}
}

func TestUninstallMissingFileIsNoOp(t *testing.T) {
	home := t.TempDir()
	o, out, _ := testOptions(t, home)

	if err := Uninstall(o); err != nil {
		t.Fatalf("Uninstall on missing file: %v", err)
	}

	// Uninstalling against a missing file must not create a settings.json.
	if _, err := os.Stat(settingsFile(home)); !os.IsNotExist(err) {
		t.Errorf("uninstall created settings file from nothing: err=%v", err)
	}
	if n := backupCount(t, home); n != 0 {
		t.Errorf("uninstall on missing file wrote %d backups, want 0", n)
	}
	if !strings.Contains(out.String(), "nothing to remove") {
		t.Errorf("uninstall missing-file output missing note: %q", out.String())
	}
}

func TestUninstallDryRunWritesNothing(t *testing.T) {
	home := t.TempDir()
	o, _, _ := testOptions(t, home)
	if err := Install(o); err != nil {
		t.Fatalf("Install: %v", err)
	}
	before, err := os.ReadFile(settingsFile(home))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	backupsBefore := backupCount(t, home)

	var out strings.Builder
	o.Stdout = &out
	o.DryRun = true
	if err := Uninstall(o); err != nil {
		t.Fatalf("Uninstall dry-run: %v", err)
	}

	after, err := os.ReadFile(settingsFile(home))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if string(after) != string(before) {
		t.Errorf("uninstall dry-run modified settings:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if n := backupCount(t, home); n != backupsBefore {
		t.Errorf("uninstall dry-run wrote a backup (%d, want %d)", n, backupsBefore)
	}
	if !strings.Contains(out.String(), "dry-run") {
		t.Errorf("uninstall dry-run output missing marker: %q", out.String())
	}
}

func TestUninstallNoFlickHooksLeavesFileUntouched(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// A file with only foreign content, formatted differently from flick's
	// canonical output (tabs, no trailing newline). Uninstall must not reformat
	// it or leave a backup behind: there is nothing of flick's to remove.
	prior := []byte("{\n\t\"model\": \"x\",\n\t\"hooks\": {\n\t\t\"Stop\": [{\"hooks\": [{\"type\": \"command\", \"command\": \"/opt/other.py\"}]}]\n\t}\n}")
	if err := os.WriteFile(settingsFile(home), prior, 0o644); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	o, out, _ := testOptions(t, home)
	if err := Uninstall(o); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}

	after, err := os.ReadFile(settingsFile(home))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if string(after) != string(prior) {
		t.Errorf("uninstall reformatted a file with no flick hooks:\nbefore:\n%s\nafter:\n%s", prior, after)
	}
	if n := backupCount(t, home); n != 0 {
		t.Errorf("uninstall on a no-flick file wrote %d backups, want 0", n)
	}
	if !strings.Contains(out.String(), "nothing to remove") {
		t.Errorf("uninstall no-flick output missing note: %q", out.String())
	}
}

func TestInstallUnreadableFileErrors(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses file permission checks")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// A settings.json that exists but cannot be opened must surface an error, not
	// be mistaken for a missing file and overwritten.
	path := settingsFile(home)
	if err := os.WriteFile(path, []byte(`{"model":"x"}`), 0o000); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	o, _, _ := testOptions(t, home)
	if err := Install(o); err == nil {
		t.Fatal("Install: expected error on an unreadable settings file")
	}
	// The read failed before any write, so no backup should exist.
	if n := backupCount(t, home); n != 0 {
		t.Errorf("got %d backups, want 0 (read failed before any write)", n)
	}
}

func TestInstallMalformedJSONLeavesFileUntouched(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	bad := []byte(`{"hooks": ]`)
	if err := os.WriteFile(settingsFile(home), bad, 0o644); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	o, _, _ := testOptions(t, home)
	if err := Install(o); err == nil {
		t.Fatal("Install: expected error on malformed JSON")
	}

	got, err := os.ReadFile(settingsFile(home))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if string(got) != string(bad) {
		t.Errorf("malformed file was modified:\ngot:  %s\nwant: %s", got, bad)
	}
	if n := backupCount(t, home); n != 0 {
		t.Errorf("malformed file produced %d backups, want 0", n)
	}
}

func TestUninstallRestoresPriorShape(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	prior := []byte(`{
	  "model": "x",
	  "hooks": {
	    "SessionEnd": [
	      {"hooks": [{"type": "command", "command": "/opt/other.py"}]}
	    ]
	  }
	}`)
	if err := os.WriteFile(settingsFile(home), prior, 0o644); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	o, _, _ := testOptions(t, home)
	if err := Install(o); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if err := Uninstall(o); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}

	data, err := os.ReadFile(settingsFile(home))
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	// Foreign hook preserved, flick events pruned.
	if !strings.Contains(string(data), "/opt/other.py") {
		t.Error("foreign hook dropped on uninstall")
	}
	hooks := parseHooks(t, data)
	for _, ev := range []string{"UserPromptSubmit", "Stop", "Notification"} {
		if _, ok := hooks[ev]; ok {
			t.Errorf("event %s should be pruned after uninstall", ev)
		}
	}
	if !strings.Contains(string(data), `"model"`) {
		t.Error("unrelated key dropped on uninstall")
	}
}

func TestInstallMissingHOMEErrors(t *testing.T) {
	o := Options{
		Getenv:     func(string) string { return "" },
		Executable: func() (string, error) { return testBin, nil },
		Stdout:     &strings.Builder{},
		Stderr:     &strings.Builder{},
	}
	if err := Install(o); err == nil {
		t.Error("Install: expected error when HOME is unset")
	}
}
