// Package config loads flick's theme/appearance settings. Resolution starts
// from built-in defaults (signal/light), overlays an optional YAML file, then
// overlays the FLICK_THEME / FLICK_APPEARANCE environment shortcuts (env wins).
// It is fail-soft: a missing file yields defaults with no error, and a malformed
// file yields the default-filled Config plus a non-nil error for the caller to
// log. It never panics.
package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// configFileMode is used for a freshly written config.yaml and for any backup
// taken before overwriting it.
const configFileMode = 0o644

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

// InitOptions bundles the injectable dependencies of Init so the real HOME is
// never touched in tests. Getenv resolves the environment (locating the target
// path); Stdout/Stderr receive user-facing output; Theme/Appearance are the
// values baked into the template (empty means use the built-in defaults); Force
// overwrites an existing file after taking a backup; DryRun prints the path and
// content and writes nothing; Now supplies the backup timestamp (defaults to
// time.Now when nil).
type InitOptions struct {
	Getenv     func(string) string
	Stdout     io.Writer
	Stderr     io.Writer
	Theme      string
	Appearance string
	Force      bool
	DryRun     bool
	Now        func() time.Time
}

// Init writes a commented config.yaml to the first configured destination
// ($FLICK_CONFIG → $XDG_CONFIG_HOME/flick → $HOME/.config/flick), creating
// parent directories. An existing file is left untouched (returning nil so the
// caller exits 0) unless Force is set, in which case the prior contents are
// backed up to config.yaml.bak-<unix-nano-ts> before the file is overwritten. The
// write is atomic (temp file in the destination dir + os.Rename) so a failure
// never leaves a partial file. With DryRun nothing is written.
func Init(o InitOptions) error {
	path := targetPath(o.Getenv)
	if path == "" {
		return fmt.Errorf("cannot locate config destination: set FLICK_CONFIG, XDG_CONFIG_HOME, or HOME")
	}

	theme := o.Theme
	if theme == "" {
		theme = defaultTheme
	}
	appearance := o.Appearance
	if appearance == "" {
		appearance = defaultAppearance
	}
	content := []byte(renderTemplate(theme, appearance))

	existing, existed, mode, err := readConfigFile(path)
	if err != nil {
		return err
	}

	// Dry-run mirrors the real decision: an existing file without --force is a
	// no-op, so report that rather than implying a write that would not happen.
	if o.DryRun {
		if existed && !o.Force {
			_, _ = fmt.Fprintf(o.Stdout, "flick init (dry-run): config already exists at %s; would not overwrite (use --force)\n", path)
			return nil
		}
		if existed {
			_, _ = fmt.Fprintf(o.Stdout, "flick init (dry-run): would back up %s then write %s\n", path, path)
		} else {
			_, _ = fmt.Fprintf(o.Stdout, "flick init (dry-run): would write %s\n", path)
		}
		_, _ = fmt.Fprintf(o.Stdout, "--- resulting config.yaml ---\n%s", content)
		_, _ = fmt.Fprintln(o.Stdout, "--- (dry-run: no changes written) ---")
		return nil
	}

	if existed && !o.Force {
		_, _ = fmt.Fprintf(o.Stdout, "flick init: config already exists at %s; use --force to overwrite\n", path)
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	// Back up the prior contents before overwriting them, preserving the source
	// file's mode so a restricted config is not exposed by a wider backup.
	if existed {
		if err := backupConfig(path, existing, mode, o.Now); err != nil {
			return err
		}
	}

	if err := atomicWriteConfig(path, content, mode); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(o.Stdout, "flick init: wrote %s\n", path)
	return nil
}

// readConfigFile reads the config file plus the mode to preserve when rewriting
// it. A non-existent file is not an error: it returns nil bytes, existed=false,
// and the default mode so a fresh file is created with sane permissions.
func readConfigFile(path string) (data []byte, existed bool, mode os.FileMode, err error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, configFileMode, nil
		}
		return nil, false, configFileMode, fmt.Errorf("open config %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return nil, false, configFileMode, fmt.Errorf("stat config %s: %w", path, err)
	}
	data, err = io.ReadAll(f)
	if err != nil {
		return nil, false, configFileMode, fmt.Errorf("read config %s: %w", path, err)
	}
	return data, true, info.Mode().Perm(), nil
}

// backupConfig writes the pre-change contents to a timestamped sibling
// (config.yaml.bak-<unix-nano-ts>) so a user can recover the prior file. now
// supplies the timestamp (defaulting to time.Now) and the source mode is reused
// so the backup never widens permissions. Nanosecond granularity (matching
// internal/install) keeps successive backups within the same second distinct.
func backupConfig(path string, data []byte, mode os.FileMode, now func() time.Time) error {
	if now == nil {
		now = time.Now
	}
	bak := fmt.Sprintf("%s.bak-%d", path, now().UnixNano())
	if err := os.WriteFile(bak, data, mode); err != nil {
		return fmt.Errorf("write backup %s: %w", bak, err)
	}
	return nil
}

// atomicWriteConfig writes data to a temp file in the target directory and
// renames it over path, so a reader never observes a partially written config.
func atomicWriteConfig(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace config %s: %w", path, err)
	}
	return nil
}
