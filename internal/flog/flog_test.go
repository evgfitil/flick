package flog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGetenv builds a getenv function backed by a fixed map.
func fakeGetenv(vars map[string]string) func(string) string {
	return func(key string) string {
		return vars[key]
	}
}

func TestEnabled(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want bool
	}{
		{
			name: "disabled by default",
			vars: map[string]string{},
			want: false,
		},
		{
			name: "FLICK_DEBUG=1 with HOME enables",
			vars: map[string]string{"FLICK_DEBUG": "1", "HOME": "/home/u"},
			want: true,
		},
		{
			name: "FLICK_DEBUG=1 without a base dir stays disabled",
			vars: map[string]string{"FLICK_DEBUG": "1"},
			want: false,
		},
		{
			name: "FLICK_DEBUG other value does not enable",
			vars: map[string]string{"FLICK_DEBUG": "true"},
			want: false,
		},
		{
			name: "FLICK_LOG path enables",
			vars: map[string]string{"FLICK_LOG": "/tmp/flick.log"},
			want: true,
		},
		{
			name: "empty FLICK_LOG does not enable",
			vars: map[string]string{"FLICK_LOG": ""},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := New(fakeGetenv(tt.vars)).Enabled(); got != tt.want {
				t.Errorf("Enabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestLogfDisabledWritesNothing confirms the default no-op never touches disk.
func TestLogfDisabledWritesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flick.log")

	l := New(fakeGetenv(map[string]string{}))
	l.Logf("should not appear %d", 1)

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("expected no log file, stat err = %v", err)
	}
}

// TestLogfHonorsExplicitPath confirms FLICK_LOG is used verbatim and a line is
// written.
func TestLogfHonorsExplicitPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "flick.log")

	l := New(fakeGetenv(map[string]string{"FLICK_LOG": path}))
	l.Logf("hello %s", "world")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !strings.Contains(string(data), "hello world") {
		t.Errorf("log content = %q, want it to contain %q", data, "hello world")
	}
}

// TestLogfAppends confirms successive lines accumulate rather than truncate.
func TestLogfAppends(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flick.log")

	l := New(fakeGetenv(map[string]string{"FLICK_LOG": path}))
	l.Logf("first")
	l.Logf("second")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	got := string(data)
	if !strings.Contains(got, "first") || !strings.Contains(got, "second") {
		t.Errorf("log content = %q, want both lines", got)
	}
	if lines := strings.Count(strings.TrimSpace(got), "\n") + 1; lines != 2 {
		t.Errorf("line count = %d, want 2", lines)
	}
}

// TestDebugLogPath verifies FLICK_DEBUG=1 routes to $XDG_STATE_HOME/flick.
func TestDebugLogPath(t *testing.T) {
	xdg := t.TempDir()

	l := New(fakeGetenv(map[string]string{
		"FLICK_DEBUG":    "1",
		"XDG_STATE_HOME": xdg,
	}))
	l.Logf("debug line")

	want := filepath.Join(xdg, "flick", "flick.log")
	data, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", want, err)
	}
	if !strings.Contains(string(data), "debug line") {
		t.Errorf("log content = %q, want it to contain %q", data, "debug line")
	}
}

// TestDebugLogPathFallback verifies the ~/.local/state fallback when
// XDG_STATE_HOME is unset.
func TestDebugLogPathFallback(t *testing.T) {
	home := t.TempDir()

	l := New(fakeGetenv(map[string]string{
		"FLICK_DEBUG": "1",
		"HOME":        home,
	}))
	l.Logf("fallback line")

	want := filepath.Join(home, ".local", "state", "flick", "flick.log")
	if _, err := os.Stat(want); err != nil {
		t.Errorf("expected log at %q, stat err = %v", want, err)
	}
}

// TestDebugLogDisabledWithoutBaseDir confirms FLICK_DEBUG=1 leaves the logger
// disabled when neither XDG_STATE_HOME nor HOME is set, so flick never writes a
// CWD-relative log file.
func TestDebugLogDisabledWithoutBaseDir(t *testing.T) {
	l := New(fakeGetenv(map[string]string{"FLICK_DEBUG": "1"}))
	if l.Enabled() {
		t.Error("expected logger disabled when no base dir resolves")
	}
}

// TestLogfNilReceiver confirms a nil logger is a safe no-op for fail-soft callers.
func TestLogfNilReceiver(t *testing.T) {
	var l *Logger
	if l.Enabled() {
		t.Error("nil logger should be disabled")
	}
	l.Logf("should not panic")
}
