// Package flog implements flick's opt-in diagnostics log. It is silent and
// no-op by default; it activates only when FLICK_DEBUG=1 or FLICK_LOG=<path> is
// set, so flick never writes to disk unless the user asks for diagnostics.
package flog

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Logger writes diagnostic lines to a file when enabled. The zero value is a
// disabled, safe-to-call no-op.
type Logger struct {
	path string // empty means disabled
}

// New builds a Logger from the environment. getenv supplies environment lookups
// so callers and tests can inject values. The logger is enabled when FLICK_LOG
// names a file (used verbatim) or FLICK_DEBUG=1 (writes to
// $XDG_STATE_HOME/flick/flick.log, falling back to ~/.local/state/flick/). Any
// other state leaves the logger disabled.
func New(getenv func(string) string) *Logger {
	if path := getenv("FLICK_LOG"); path != "" {
		return &Logger{path: path}
	}
	if getenv("FLICK_DEBUG") == "1" {
		// Only enable the default debug log when a base directory resolves to an
		// absolute path; otherwise we would write into the process CWD, which is
		// surprising. In that case leave the logger disabled.
		if base := stateDir(getenv); base != "" {
			return &Logger{path: filepath.Join(base, "flick", "flick.log")}
		}
	}
	return &Logger{}
}

// Enabled reports whether the logger writes anything.
func (l *Logger) Enabled() bool {
	return l != nil && l.path != ""
}

// Logf appends a timestamped diagnostic line. It is a no-op when the logger is
// disabled and fail-soft on any I/O error: diagnostics must never disrupt the
// hook, so write failures are swallowed.
func (l *Logger) Logf(format string, args ...any) {
	if !l.Enabled() {
		return
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = fmt.Fprintf(f, "%s %s\n", time.Now().UTC().Format(time.RFC3339), fmt.Sprintf(format, args...))
}

// stateDir resolves the base directory for the default debug log, honoring
// XDG_STATE_HOME and falling back to ~/.local/state per the XDG Base Directory
// spec. It returns an empty string when neither XDG_STATE_HOME nor HOME is set,
// so callers can avoid writing to a relative (CWD-relative) path.
func stateDir(getenv func(string) string) string {
	if dir := getenv("XDG_STATE_HOME"); dir != "" {
		return dir
	}
	if home := getenv("HOME"); home != "" {
		return filepath.Join(home, ".local", "state")
	}
	return ""
}
