package install

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// defaultFileMode is used for a freshly created settings.json. When an existing
// file is rewritten or backed up, its current mode is preserved instead.
const defaultFileMode = 0o644

// Options bundles the injectable dependencies of install/uninstall so the real
// HOME and binary are never touched in tests. Getenv resolves the environment
// (HOME locates ~/.claude/settings.json); Executable resolves flick's absolute
// path for the hook command; Stdout/Stderr receive user-facing output; DryRun
// prints a summary and writes nothing.
type Options struct {
	Getenv     func(string) string
	Executable func() (string, error)
	Stdout     io.Writer
	Stderr     io.Writer
	DryRun     bool
}

// Install registers flick's four hooks in ~/.claude/settings.json, writing the
// absolute binary path so the hook works regardless of the hook environment's
// PATH. It is idempotent (re-running updates an existing flick hook in place).
// A missing or empty settings file is treated as an empty config. Malformed
// JSON is a hard error: nothing is written. Unless DryRun is set, the prior
// file is backed up (only when the write changes it) before the updated file is
// written atomically.
func Install(o Options) error {
	binPath, err := o.Executable()
	if err != nil {
		return fmt.Errorf("resolve flick binary path: %w", err)
	}
	if err := apply(o, "install", func(existing []byte) ([]byte, error) {
		return merge(existing, binPath)
	}); err != nil {
		return err
	}
	// Print Kitty remote-control guidance after wiring the hooks; this never
	// edits kitty.conf, it only tells the user what to configure. Skipped on a
	// dry run so its output stays limited to the settings.json preview.
	if !o.DryRun {
		printKittyGuidance(o.Stdout, o.Getenv)
	}
	return nil
}

// Uninstall strips flick's hooks from ~/.claude/settings.json, pruning emptied
// event arrays and leaving foreign hooks and unrelated keys intact. It shares
// Install's IO contract: backup-then-atomic-write, fail-soft on a missing file,
// hard error (no write) on malformed JSON.
func Uninstall(o Options) error {
	return apply(o, "uninstall", remove)
}

// apply reads the settings file, runs transform to produce the updated bytes,
// and persists the result (unless DryRun). The settings file is read once; a
// non-existent file yields an empty input. transform failures (malformed JSON)
// abort before any write so the file is never corrupted.
func apply(o Options, action string, transform func([]byte) ([]byte, error)) error {
	path, err := settingsPath(o.Getenv)
	if err != nil {
		return err
	}

	existing, existed, mode, err := readSettings(path)
	if err != nil {
		return err
	}

	// Uninstalling against a missing file has nothing to remove; return without
	// creating an empty settings.json the user never had.
	if !existed && action == "uninstall" {
		_, _ = fmt.Fprintf(o.Stdout, "flick uninstall: no settings file at %s; nothing to remove\n", path)
		return nil
	}

	updated, err := transform(existing)
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}

	if o.DryRun {
		printSummary(o.Stdout, action, path, updated)
		return nil
	}

	// Decide whether flick's hooks actually changed. Comparing against a canonical
	// round-trip of the existing file (not its raw bytes) means a differently
	// formatted file flick has no hooks in is left untouched: an uninstall finds
	// nothing to remove and an idempotent re-install is a no-op, neither rewriting
	// the file nor leaving a spurious backup.
	if existed {
		canonical, ok := canonicalize(existing)
		unchanged := bytes.Equal(canonical, updated)
		if !ok {
			unchanged = bytes.Equal(existing, updated)
		}
		if unchanged {
			if action == "uninstall" {
				_, _ = fmt.Fprintf(o.Stdout, "flick uninstall: no flick hooks in %s; nothing to remove\n", path)
			} else {
				_, _ = fmt.Fprintf(o.Stdout, "flick install: %s already up to date; no changes\n", path)
			}
			return nil
		}
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create settings directory: %w", err)
	}

	// Back up the prior contents before overwriting them, preserving the source
	// file's mode so a restricted settings.json (e.g. 0600) is not exposed by a
	// world-readable backup.
	if existed {
		if err := backup(path, existing, mode); err != nil {
			return err
		}
	}

	if err := atomicWrite(path, updated, mode); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(o.Stdout, "flick %s: wrote %s\n", action, path)
	return nil
}

// readSettings reads the settings file and the mode to preserve when rewriting
// it. The mode is taken from the same open handle as the contents, so a rewrite
// can never carry the permission bits of a file other than the one it read. A
// non-existent file is not an error: it returns nil bytes, existed=false, and
// the default mode so callers start from an empty config.
func readSettings(path string) (data []byte, existed bool, mode os.FileMode, err error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, defaultFileMode, nil
		}
		return nil, false, defaultFileMode, fmt.Errorf("open settings %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return nil, false, defaultFileMode, fmt.Errorf("stat settings %s: %w", path, err)
	}
	data, err = io.ReadAll(f)
	if err != nil {
		return nil, false, defaultFileMode, fmt.Errorf("read settings %s: %w", path, err)
	}
	return data, true, info.Mode().Perm(), nil
}

// backup writes the pre-change file contents to a timestamped sibling
// (settings.json.bak-<unix-nanos>) so a user can recover the prior state. The
// nanosecond stamp keeps successive backups within the same second distinct.
// The source file's mode is reused so the backup never widens permissions.
func backup(path string, data []byte, mode os.FileMode) error {
	bak := fmt.Sprintf("%s.bak-%d", path, time.Now().UnixNano())
	if err := os.WriteFile(bak, data, mode); err != nil {
		return fmt.Errorf("write backup %s: %w", bak, err)
	}
	return nil
}

// atomicWrite writes data to a temp file in the target directory and renames it
// over path, so a reader never observes a partially written settings file.
func atomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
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
		return fmt.Errorf("replace settings %s: %w", path, err)
	}
	return nil
}

// printSummary renders the dry-run output: the action, the target path, and the
// settings content that would be written, with an explicit no-write note.
func printSummary(w io.Writer, action, path string, updated []byte) {
	_, _ = fmt.Fprintf(w, "flick %s (dry-run): would write %s\n", action, path)
	_, _ = fmt.Fprintf(w, "--- resulting settings.json ---\n%s", updated)
	_, _ = fmt.Fprintln(w, "--- (dry-run: no changes written) ---")
}

// settingsPath resolves ~/.claude/settings.json from HOME. An unset HOME is an
// error since the target cannot be located.
func settingsPath(getenv func(string) string) (string, error) {
	home := getenv("HOME")
	if home == "" {
		return "", fmt.Errorf("HOME is not set; cannot locate settings.json")
	}
	return filepath.Join(home, ".claude", "settings.json"), nil
}
