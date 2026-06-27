// Package config loads flick's theme/appearance settings. Resolution starts
// from built-in defaults (signal/light), overlays an optional YAML file, then
// overlays the FLICK_THEME / FLICK_APPEARANCE environment shortcuts (env wins).
// It is fail-soft: a missing file yields defaults with no error, and a malformed
// file yields the default-filled Config plus a non-nil error for the caller to
// log. It never panics.
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Built-in defaults, mirroring the state package's built-in default theme.
const (
	defaultTheme      = "signal"
	defaultAppearance = "light"
)

// Config holds the resolved theme selection. Values are not validated here;
// unknown names are left for the caller to detect (and fall back) via the
// state package predicates.
type Config struct {
	Theme      string `yaml:"theme"`
	Appearance string `yaml:"appearance"`
}

// fileConfig mirrors Config but uses pointers so an absent YAML key leaves the
// existing (default) value untouched instead of zeroing it.
type fileConfig struct {
	Theme      *string `yaml:"theme"`
	Appearance *string `yaml:"appearance"`
}

// Load builds a Config from defaults, the YAML file (if any), and environment
// shortcuts. getenv supplies environment lookups so callers and tests can inject
// values. The returned Config always has both fields populated. A non-nil error
// signals a malformed config file; the Config is still safe to use (defaults
// plus any env overrides applied).
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{Theme: defaultTheme, Appearance: defaultAppearance}

	path := configPath(getenv)
	fileErr := overlayFile(&cfg, path)

	// Environment shortcuts take precedence over the file.
	if v := getenv("FLICK_THEME"); v != "" {
		cfg.Theme = v
	}
	if v := getenv("FLICK_APPEARANCE"); v != "" {
		cfg.Appearance = v
	}

	return cfg, fileErr
}

// overlayFile reads the YAML file at path and overlays any present keys onto cfg.
// A missing path or empty path is not an error. A read or parse failure returns
// a non-nil error while leaving cfg unchanged.
func overlayFile(cfg *Config, path string) error {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read config %s: %w", path, err)
	}

	var fc fileConfig
	if err := yaml.Unmarshal(data, &fc); err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}
	if fc.Theme != nil {
		cfg.Theme = *fc.Theme
	}
	if fc.Appearance != nil {
		cfg.Appearance = *fc.Appearance
	}
	return nil
}

// configPath resolves the config file path, returning the first candidate that
// exists: $FLICK_CONFIG (used verbatim, even if absent, so an explicit override
// surfaces its own read error) → $XDG_CONFIG_HOME/flick/config.yaml →
// $HOME/.config/flick/config.yaml. It returns an empty string when no candidate
// is configured.
func configPath(getenv func(string) string) string {
	if p := getenv("FLICK_CONFIG"); p != "" {
		return p
	}
	if dir := getenv("XDG_CONFIG_HOME"); dir != "" {
		p := filepath.Join(dir, "flick", "config.yaml")
		if fileExists(p) {
			return p
		}
	}
	if home := getenv("HOME"); home != "" {
		p := filepath.Join(home, ".config", "flick", "config.yaml")
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// fileExists reports whether path names an existing regular file (or any
// non-directory entry that can be stat'd).
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// targetPath resolves the destination path for writing a config file, returning
// the first *configured* candidate regardless of whether it exists:
// $FLICK_CONFIG (verbatim) → $XDG_CONFIG_HOME/flick/config.yaml →
// $HOME/.config/flick/config.yaml. Unlike configPath it does not require the
// file to exist, so `flick init` can create it. It returns an empty string when
// no candidate is configured.
func targetPath(getenv func(string) string) string {
	if p := getenv("FLICK_CONFIG"); p != "" {
		return p
	}
	if dir := getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "flick", "config.yaml")
	}
	if home := getenv("HOME"); home != "" {
		return filepath.Join(home, ".config", "flick", "config.yaml")
	}
	return ""
}

// renderTemplate returns a commented config.yaml with theme and appearance set
// to the given values and option/default hints in comments.
func renderTemplate(theme, appearance string) string {
	return fmt.Sprintf(`# flick configuration
theme: %s       # signal | terra | glacier   (default: signal)
appearance: %s   # light | dark               (default: light)
`, theme, appearance)
}
