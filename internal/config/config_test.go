package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// envFunc returns a getenv func backed by the given map.
func envFunc(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// writeFile writes content to a fresh file under dir and returns its path.
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return p
}

func TestLoadDefaults(t *testing.T) {
	// No env, no file: defaults returned with no error.
	cfg, err := Load(envFunc(nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "signal" || cfg.Appearance != "light" {
		t.Fatalf("got %+v, want signal/light", cfg)
	}
}

func TestLoadFromFLICKConfig(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "custom.yaml", "theme: terra\nappearance: dark\n")

	cfg, err := Load(envFunc(map[string]string{"FLICK_CONFIG": path}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "terra" || cfg.Appearance != "dark" {
		t.Fatalf("got %+v, want terra/dark", cfg)
	}
}

func TestLoadPartialFileKeepsDefaults(t *testing.T) {
	dir := t.TempDir()
	// Only theme set: appearance must stay at its default.
	path := writeFile(t, dir, "config.yaml", "theme: glacier\n")

	cfg, err := Load(envFunc(map[string]string{"FLICK_CONFIG": path}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "glacier" || cfg.Appearance != "light" {
		t.Fatalf("got %+v, want glacier/light", cfg)
	}
}

func TestLoadXDGPathResolution(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "flick/config.yaml", "theme: terra\n")

	cfg, err := Load(envFunc(map[string]string{"XDG_CONFIG_HOME": dir}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "terra" {
		t.Fatalf("got %+v, want theme terra from XDG path", cfg)
	}
}

func TestLoadHOMEPathResolution(t *testing.T) {
	home := t.TempDir()
	writeFile(t, home, ".config/flick/config.yaml", "theme: glacier\n")

	cfg, err := Load(envFunc(map[string]string{"HOME": home}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "glacier" {
		t.Fatalf("got %+v, want theme glacier from HOME path", cfg)
	}
}

func TestLoadXDGWinsOverHOME(t *testing.T) {
	xdg := t.TempDir()
	home := t.TempDir()
	writeFile(t, xdg, "flick/config.yaml", "theme: terra\n")
	writeFile(t, home, ".config/flick/config.yaml", "theme: glacier\n")

	cfg, err := Load(envFunc(map[string]string{"XDG_CONFIG_HOME": xdg, "HOME": home}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "terra" {
		t.Fatalf("got %+v, want XDG to win (terra)", cfg)
	}
}

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "does-not-exist.yaml")

	cfg, err := Load(envFunc(map[string]string{"FLICK_CONFIG": missing}))
	if err != nil {
		t.Fatalf("missing file must not error, got: %v", err)
	}
	if cfg.Theme != "signal" || cfg.Appearance != "light" {
		t.Fatalf("got %+v, want defaults", cfg)
	}
}

func TestLoadMalformedYAMLReturnsDefaultsAndError(t *testing.T) {
	dir := t.TempDir()
	// Invalid YAML: a mapping value that cannot parse into the struct.
	path := writeFile(t, dir, "config.yaml", "theme: [terra\n  bad")

	cfg, err := Load(envFunc(map[string]string{"FLICK_CONFIG": path}))
	if err == nil {
		t.Fatalf("malformed YAML must return an error")
	}
	if cfg.Theme != "signal" || cfg.Appearance != "light" {
		t.Fatalf("got %+v, want defaults despite parse error", cfg)
	}
}

func TestLoadUnreadablePathReturnsDefaultsAndError(t *testing.T) {
	// FLICK_CONFIG pointing at a directory reaches overlayFile (configPath uses
	// it verbatim) and os.ReadFile fails with a non-IsNotExist error: Load must
	// surface that error while still yielding defaults.
	dir := t.TempDir()

	cfg, err := Load(envFunc(map[string]string{"FLICK_CONFIG": dir}))
	if err == nil {
		t.Fatalf("a directory path must return a read error")
	}
	if cfg.Theme != "signal" || cfg.Appearance != "light" {
		t.Fatalf("got %+v, want defaults despite read error", cfg)
	}
}

func TestLoadXDGMissingFallsBackToHOME(t *testing.T) {
	// XDG_CONFIG_HOME is set but holds no flick/config.yaml: configPath must skip
	// it and fall through to the HOME candidate.
	xdg := t.TempDir() // empty: no flick/config.yaml
	home := t.TempDir()
	writeFile(t, home, ".config/flick/config.yaml", "theme: glacier\n")

	cfg, err := Load(envFunc(map[string]string{"XDG_CONFIG_HOME": xdg, "HOME": home}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "glacier" {
		t.Fatalf("got %+v, want HOME fallback (glacier)", cfg)
	}
}

func TestLoadEnvOverridesFile(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "config.yaml", "theme: terra\nappearance: dark\n")

	cfg, err := Load(envFunc(map[string]string{
		"FLICK_CONFIG":     path,
		"FLICK_THEME":      "glacier",
		"FLICK_APPEARANCE": "light",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "glacier" || cfg.Appearance != "light" {
		t.Fatalf("got %+v, want env to win (glacier/light)", cfg)
	}
}

func TestLoadEnvOverridesDefaultsWithoutFile(t *testing.T) {
	cfg, err := Load(envFunc(map[string]string{"FLICK_THEME": "terra"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Theme != "terra" || cfg.Appearance != "light" {
		t.Fatalf("got %+v, want terra/light", cfg)
	}
}

func TestTargetPath(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "FLICK_CONFIG verbatim wins",
			env:  map[string]string{"FLICK_CONFIG": "/tmp/custom.yaml", "XDG_CONFIG_HOME": "/xdg", "HOME": "/home/u"},
			want: "/tmp/custom.yaml",
		},
		{
			name: "XDG wins over HOME",
			env:  map[string]string{"XDG_CONFIG_HOME": "/xdg", "HOME": "/home/u"},
			want: filepath.Join("/xdg", "flick", "config.yaml"),
		},
		{
			name: "HOME fallback",
			env:  map[string]string{"HOME": "/home/u"},
			want: filepath.Join("/home/u", ".config", "flick", "config.yaml"),
		},
		{
			name: "absent file still returns the configured path",
			env:  map[string]string{"FLICK_CONFIG": "/does/not/exist.yaml"},
			want: "/does/not/exist.yaml",
		},
		{
			name: "no env configured yields empty",
			env:  nil,
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := targetPath(envFunc(tt.env)); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderTemplate(t *testing.T) {
	// Defaults appear and comments are present.
	out := renderTemplate("signal", "light")
	for _, want := range []string{
		"# flick configuration",
		"theme: signal",
		"appearance: light",
		"signal | terra | glacier",
		"light | dark",
		"(default: signal)",
		"(default: light)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered template missing %q in:\n%s", want, out)
		}
	}

	// Custom values are substituted.
	out = renderTemplate("terra", "dark")
	if !strings.Contains(out, "theme: terra") || !strings.Contains(out, "appearance: dark") {
		t.Fatalf("custom values not substituted in:\n%s", out)
	}
}

func TestInitCreatesDefaultFile(t *testing.T) {
	home := t.TempDir()
	var out bytes.Buffer
	err := Init(InitOptions{
		Getenv: envFunc(map[string]string{"HOME": home}),
		Stdout: &out,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	path := filepath.Join(home, ".config", "flick", "config.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("config not written: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "theme: signal") || !strings.Contains(content, "appearance: light") {
		t.Fatalf("default values missing in:\n%s", content)
	}
	if !strings.Contains(out.String(), "wrote "+path) {
		t.Fatalf("missing wrote notice in output: %q", out.String())
	}
}

func TestInitCreatesCustomValues(t *testing.T) {
	home := t.TempDir()
	err := Init(InitOptions{
		Getenv:     envFunc(map[string]string{"HOME": home}),
		Stdout:     &bytes.Buffer{},
		Theme:      "terra",
		Appearance: "dark",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".config", "flick", "config.yaml"))
	if err != nil {
		t.Fatalf("config not written: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "theme: terra") || !strings.Contains(content, "appearance: dark") {
		t.Fatalf("custom values missing in:\n%s", content)
	}
}

func TestInitRespectsPathSources(t *testing.T) {
	t.Run("FLICK_CONFIG verbatim", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "nested", "custom.yaml")
		err := Init(InitOptions{
			Getenv: envFunc(map[string]string{"FLICK_CONFIG": path}),
			Stdout: &bytes.Buffer{},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("file not at FLICK_CONFIG path: %v", err)
		}
	})
	t.Run("XDG wins over HOME", func(t *testing.T) {
		xdg := t.TempDir()
		home := t.TempDir()
		err := Init(InitOptions{
			Getenv: envFunc(map[string]string{"XDG_CONFIG_HOME": xdg, "HOME": home}),
			Stdout: &bytes.Buffer{},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, err := os.Stat(filepath.Join(xdg, "flick", "config.yaml")); err != nil {
			t.Fatalf("file not at XDG path: %v", err)
		}
		if _, err := os.Stat(filepath.Join(home, ".config", "flick", "config.yaml")); err == nil {
			t.Fatalf("HOME path should not have been written")
		}
	})
}

func TestInitNoDestinationConfigured(t *testing.T) {
	err := Init(InitOptions{
		Getenv: envFunc(nil),
		Stdout: &bytes.Buffer{},
	})
	if err == nil {
		t.Fatalf("expected an error when no destination is configured")
	}
}

func TestInitNoOverwriteWithoutForce(t *testing.T) {
	home := t.TempDir()
	path := writeFile(t, home, ".config/flick/config.yaml", "theme: glacier\n")

	var out bytes.Buffer
	err := Init(InitOptions{
		Getenv: envFunc(map[string]string{"HOME": home}),
		Stdout: &out,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != "theme: glacier\n" {
		t.Fatalf("existing file was modified: %q", string(data))
	}
	if !strings.Contains(out.String(), "already exists") {
		t.Fatalf("missing already-exists notice: %q", out.String())
	}
}

func TestInitForceBacksUpThenOverwrites(t *testing.T) {
	home := t.TempDir()
	path := writeFile(t, home, ".config/flick/config.yaml", "theme: glacier\n")

	stamp := time.Unix(1700000000, 0)
	err := Init(InitOptions{
		Getenv: envFunc(map[string]string{"HOME": home}),
		Stdout: &bytes.Buffer{},
		Force:  true,
		Theme:  "terra",
		Now:    func() time.Time { return stamp },
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(data), "theme: terra") {
		t.Fatalf("file was not overwritten: %q", string(data))
	}

	bak := fmt.Sprintf("%s.bak-%d", path, stamp.UnixNano())
	bakData, err := os.ReadFile(bak)
	if err != nil {
		t.Fatalf("backup not written: %v", err)
	}
	if string(bakData) != "theme: glacier\n" {
		t.Fatalf("backup has wrong contents: %q", string(bakData))
	}
}

func TestInitDryRunWritesNothing(t *testing.T) {
	home := t.TempDir()
	var out bytes.Buffer
	err := Init(InitOptions{
		Getenv: envFunc(map[string]string{"HOME": home}),
		Stdout: &out,
		DryRun: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "flick", "config.yaml")); err == nil {
		t.Fatalf("dry-run must not write a file")
	}
	o := out.String()
	if !strings.Contains(o, "dry-run") || !strings.Contains(o, "theme: signal") {
		t.Fatalf("dry-run output missing path/content: %q", o)
	}
}

func TestInitDryRunOverExistingWithoutForceReportsNoOp(t *testing.T) {
	// A dry-run over an existing file without --force must mirror the real
	// decision (a no-op), not imply a write that would not happen.
	home := t.TempDir()
	path := writeFile(t, home, ".config/flick/config.yaml", "theme: glacier\n")

	var out bytes.Buffer
	err := Init(InitOptions{
		Getenv: envFunc(map[string]string{"HOME": home}),
		Stdout: &out,
		DryRun: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	o := out.String()
	if strings.Contains(o, "would write") {
		t.Fatalf("dry-run must not claim it would write an existing file: %q", o)
	}
	if !strings.Contains(o, "already exists") || !strings.Contains(o, "--force") {
		t.Fatalf("dry-run should report the no-op and suggest --force: %q", o)
	}
	// The file must remain untouched.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != "theme: glacier\n" {
		t.Fatalf("dry-run modified the existing file: %q", string(data))
	}
}

func TestInitForcePreservesFileMode(t *testing.T) {
	// A --force overwrite must preserve the existing file's mode (and apply it to
	// the backup) so a restricted config is never exposed by a wider rewrite.
	if os.Geteuid() == 0 {
		t.Skip("running as root: mode restrictions are not enforced")
	}
	home := t.TempDir()
	path := filepath.Join(home, ".config", "flick", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte("theme: glacier\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	stamp := time.Unix(1700000000, 0)
	err := Init(InitOptions{
		Getenv: envFunc(map[string]string{"HOME": home}),
		Stdout: &bytes.Buffer{},
		Force:  true,
		Theme:  "terra",
		Now:    func() time.Time { return stamp },
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("rewritten config mode = %o, want 600", got)
	}
	bak := fmt.Sprintf("%s.bak-%d", path, stamp.UnixNano())
	bakInfo, err := os.Stat(bak)
	if err != nil {
		t.Fatalf("stat backup: %v", err)
	}
	if got := bakInfo.Mode().Perm(); got != 0o600 {
		t.Fatalf("backup mode = %o, want 600", got)
	}
}

func TestInitWriteFailureReturnsError(t *testing.T) {
	// A real write failure (parent path is a regular file, so MkdirAll cannot
	// create the directory) must surface an error rather than silently no-op.
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	target := filepath.Join(blocker, "config.yaml")

	err := Init(InitOptions{
		Getenv: envFunc(map[string]string{"FLICK_CONFIG": target}),
		Stdout: &bytes.Buffer{},
	})
	if err == nil {
		t.Fatalf("expected an error when the destination cannot be created")
	}
}

func TestInitUnreadableExistingFileErrors(t *testing.T) {
	// An existing-but-unreadable config must error (not be mistaken for absent
	// and overwritten without a backup).
	if os.Geteuid() == 0 {
		t.Skip("running as root: unreadable files are still readable")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("theme: glacier\n"), 0o000); err != nil {
		t.Fatalf("write: %v", err)
	}

	err := Init(InitOptions{
		Getenv: envFunc(map[string]string{"FLICK_CONFIG": path}),
		Stdout: &bytes.Buffer{},
		Force:  true,
	})
	if err == nil {
		t.Fatalf("expected an error for an unreadable existing file")
	}
}
