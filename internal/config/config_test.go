package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
