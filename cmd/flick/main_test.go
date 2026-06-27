package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakePainter records the calls the orchestration makes so tests can assert the
// expected Kitty transport behavior without spawning kitten.
type fakePainter struct {
	setColors []map[string]string
	resets    int
	setErr    error
	resetErr  error
}

func (f *fakePainter) SetTabColor(colors map[string]string) error {
	f.setColors = append(f.setColors, colors)
	return f.setErr
}

func (f *fakePainter) Reset() error {
	f.resets++
	return f.resetErr
}

// envFunc builds a getenv seam from a map.
func envFunc(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// paintableEnv is the minimal environment that satisfies env.CanPaint.
func paintableEnv() map[string]string {
	return map[string]string{
		"KITTY_WINDOW_ID": "7",
		"KITTY_LISTEN_ON": "unix:/tmp/kitty-83862",
	}
}

// newTestDeps wires deps around a fake painter and the given env/stdin.
func newTestDeps(env map[string]string, stdin string, p painter, painterErr error) (deps, *bytes.Buffer, *bytes.Buffer) {
	var out, errBuf bytes.Buffer
	d := deps{
		getenv: envFunc(env),
		stdin:  strings.NewReader(stdin),
		stdout: &out,
		stderr: &errBuf,
		newPainter: func(func(string) string) (painter, error) {
			if painterErr != nil {
				return nil, painterErr
			}
			return p, nil
		},
		executable: func() (string, error) { return "/usr/local/bin/flick", nil },
	}
	return d, &out, &errBuf
}

func TestRunHookStateToPaint(t *testing.T) {
	// Default theme is Signal/light (ADR 0002); each state paints a distinct
	// active_bg and inactive_bg.
	tests := []struct {
		name           string
		event          string
		wantPaint      bool
		wantActiveBg   string
		wantInactiveBg string
	}{
		{
			name:           "UserPromptSubmit paints working (signal/light)",
			event:          `{"hook_event_name":"UserPromptSubmit"}`,
			wantPaint:      true,
			wantActiveBg:   "#b9cbd8",
			wantInactiveBg: "#cbd4d8",
		},
		{
			name:           "permission Notification paints needs-you (signal/light)",
			event:          `{"hook_event_name":"Notification","message":"Claude needs your permission"}`,
			wantPaint:      true,
			wantActiveBg:   "#ddcfb3",
			wantInactiveBg: "#dcd5c5",
		},
		{
			name:           "Stop paints sticky-done (signal/light)",
			event:          `{"hook_event_name":"Stop"}`,
			wantPaint:      true,
			wantActiveBg:   "#cdc4d8",
			wantInactiveBg: "#d4d0d8",
		},
		{
			name:           "SessionEnd resets to NONE",
			event:          `{"hook_event_name":"SessionEnd"}`,
			wantPaint:      true,
			wantActiveBg:   "NONE",
			wantInactiveBg: "NONE",
		},
		{
			name:      "unknown event is a no-op",
			event:     `{"hook_event_name":"PreToolUse"}`,
			wantPaint: false,
		},
		{
			// Matcher-only: any Notification that reaches flick paints needs-you,
			// regardless of the free-text message wording.
			name:           "Notification paints needs-you regardless of message",
			event:          `{"hook_event_name":"Notification","message":"compacting transcript"}`,
			wantPaint:      true,
			wantActiveBg:   "#ddcfb3",
			wantInactiveBg: "#dcd5c5",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &fakePainter{}
			d, _, _ := newTestDeps(paintableEnv(), tt.event, p, nil)

			runHook(d)

			if !tt.wantPaint {
				if len(p.setColors) != 0 {
					t.Fatalf("expected no paint, got %v", p.setColors)
				}
				return
			}

			if len(p.setColors) != 1 {
				t.Fatalf("expected exactly one paint call, got %d", len(p.setColors))
			}
			if got := p.setColors[0]["inactive_bg"]; got != tt.wantInactiveBg {
				t.Errorf("inactive_bg = %q, want %q", got, tt.wantInactiveBg)
			}
			if got := p.setColors[0]["active_bg"]; got != tt.wantActiveBg {
				t.Errorf("active_bg = %q, want %q", got, tt.wantActiveBg)
			}
		})
	}
}

func TestRunHookPaintsFourKeys(t *testing.T) {
	// A paint emits all four Kitty keys: the accent on active_fg/inactive_fg and
	// the per-state backgrounds on active_bg/inactive_bg (Signal/light working).
	p := &fakePainter{}
	d, _, _ := newTestDeps(paintableEnv(), `{"hook_event_name":"UserPromptSubmit"}`, p, nil)

	runHook(d)

	if len(p.setColors) != 1 {
		t.Fatalf("expected exactly one paint call, got %d", len(p.setColors))
	}
	got := p.setColors[0]
	want := map[string]string{
		"active_fg":   "#3f8fd6",
		"inactive_fg": "#3f8fd6",
		"active_bg":   "#b9cbd8",
		"inactive_bg": "#cbd4d8",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("key %q = %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("paint emitted %d keys, want %d (%v)", len(got), len(want), got)
	}
}

func TestRunHookThemeResolution(t *testing.T) {
	// Config and env shortcuts select the theme/appearance the orchestrator paints.
	tests := []struct {
		name           string
		env            map[string]string
		configYAML     string // when set, written to a temp file referenced by FLICK_CONFIG
		wantActiveBg   string
		wantInactiveBg string
	}{
		{
			name:           "FLICK_THEME selects terra/light working",
			env:            map[string]string{"FLICK_THEME": "terra"},
			wantActiveBg:   "#bdcec7",
			wantInactiveBg: "#ccd5cf",
		},
		{
			name:           "FLICK_APPEARANCE selects signal/dark working",
			env:            map[string]string{"FLICK_APPEARANCE": "dark"},
			wantActiveBg:   "#354454",
			wantInactiveBg: "#303a45",
		},
		{
			name:           "config file selects glacier/dark working",
			configYAML:     "theme: glacier\nappearance: dark\n",
			wantActiveBg:   "#324a50",
			wantInactiveBg: "#2f3e43",
		},
		{
			name:           "FLICK_THEME overrides config file",
			env:            map[string]string{"FLICK_THEME": "terra"},
			configYAML:     "theme: glacier\n",
			wantActiveBg:   "#bdcec7",
			wantInactiveBg: "#ccd5cf",
		},
		{
			name:           "unknown theme falls back to signal/light",
			env:            map[string]string{"FLICK_THEME": "bogus"},
			wantActiveBg:   "#b9cbd8",
			wantInactiveBg: "#cbd4d8",
		},
		{
			name:           "unknown appearance falls back to light",
			env:            map[string]string{"FLICK_APPEARANCE": "sepia"},
			wantActiveBg:   "#b9cbd8",
			wantInactiveBg: "#cbd4d8",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := paintableEnv()
			for k, v := range tt.env {
				env[k] = v
			}
			if tt.configYAML != "" {
				path := filepath.Join(t.TempDir(), "config.yaml")
				if err := os.WriteFile(path, []byte(tt.configYAML), 0o600); err != nil {
					t.Fatalf("write temp config: %v", err)
				}
				env["FLICK_CONFIG"] = path
			}

			p := &fakePainter{}
			d, _, _ := newTestDeps(env, `{"hook_event_name":"UserPromptSubmit"}`, p, nil)

			runHook(d)

			if len(p.setColors) != 1 {
				t.Fatalf("expected exactly one paint call, got %d", len(p.setColors))
			}
			if got := p.setColors[0]["active_bg"]; got != tt.wantActiveBg {
				t.Errorf("active_bg = %q, want %q", got, tt.wantActiveBg)
			}
			if got := p.setColors[0]["inactive_bg"]; got != tt.wantInactiveBg {
				t.Errorf("inactive_bg = %q, want %q", got, tt.wantInactiveBg)
			}
		})
	}
}

func TestRunHookMalformedConfigPaintsDefaults(t *testing.T) {
	// A malformed config file makes config.Load return an error; runHook must
	// swallow it (fail-soft) and paint the default Signal/light working palette.
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("theme: [terra\n  bad"), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	env := paintableEnv()
	env["FLICK_CONFIG"] = path

	p := &fakePainter{}
	d, _, _ := newTestDeps(env, `{"hook_event_name":"UserPromptSubmit"}`, p, nil)

	runHook(d)

	if len(p.setColors) != 1 {
		t.Fatalf("expected exactly one paint call, got %d", len(p.setColors))
	}
	if got := p.setColors[0]["active_bg"]; got != "#b9cbd8" {
		t.Errorf("active_bg = %q, want signal/light default #b9cbd8", got)
	}
}

func TestRunHookGuardFailNoPaint(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
	}{
		{name: "missing kitty env", env: map[string]string{}},
		{
			name: "under tmux",
			env: map[string]string{
				"KITTY_WINDOW_ID": "7",
				"KITTY_LISTEN_ON": "unix:/tmp/kitty-1",
				"TMUX":            "/tmp/tmux-1000/default,1,0",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &fakePainter{}
			d, _, _ := newTestDeps(tt.env, `{"hook_event_name":"Stop"}`, p, nil)

			runHook(d)

			if len(p.setColors) != 0 || p.resets != 0 {
				t.Fatalf("guard fail must not paint, got set=%v reset=%d", p.setColors, p.resets)
			}
		})
	}
}

func TestRunHookParseErrorNoPaint(t *testing.T) {
	p := &fakePainter{}
	d, _, _ := newTestDeps(paintableEnv(), "not json", p, nil)

	runHook(d)

	if len(p.setColors) != 0 {
		t.Fatalf("parse error must not paint, got %v", p.setColors)
	}
}

func TestRunHookPainterUnavailableFailSoft(t *testing.T) {
	d, _, _ := newTestDeps(paintableEnv(), `{"hook_event_name":"Stop"}`, nil, errors.New("kitten not found"))

	// Must not panic and must return cleanly even though the painter errors.
	runHook(d)
}

func TestRunHookRunnerErrorFailSoft(t *testing.T) {
	p := &fakePainter{setErr: errors.New("non-zero exit")}
	d, _, _ := newTestDeps(paintableEnv(), `{"hook_event_name":"Stop"}`, p, nil)

	// SetTabColor errors are swallowed; this is the exit-0 path.
	runHook(d)

	if len(p.setColors) != 1 {
		t.Fatalf("expected a paint attempt, got %d", len(p.setColors))
	}
}

func TestRunClearResets(t *testing.T) {
	p := &fakePainter{}
	d, _, _ := newTestDeps(paintableEnv(), "", p, nil)

	runClear(d)

	if p.resets != 1 {
		t.Fatalf("expected exactly one reset, got %d", p.resets)
	}
}

func TestRunClearGuardFailNoReset(t *testing.T) {
	p := &fakePainter{}
	d, _, _ := newTestDeps(map[string]string{}, "", p, nil)

	runClear(d)

	if p.resets != 0 {
		t.Fatalf("guard fail must not reset, got %d", p.resets)
	}
}

func TestRunClearPainterUnavailableFailSoft(t *testing.T) {
	d, _, _ := newTestDeps(paintableEnv(), "", nil, errors.New("kitten not found"))

	// Fail-soft: no panic when kitten cannot be resolved.
	runClear(d)
}

func TestRunDispatch(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string // substring expected on stdout
		wantErr  string // substring expected on stderr
	}{
		{name: "version prints version", args: []string{"version"}, wantCode: 0, wantOut: buildVersion()},
		{name: "hook returns 0", args: []string{"hook"}, wantCode: 0},
		{name: "clear returns 0", args: []string{"clear"}, wantCode: 0},
		{name: "no subcommand prints usage", args: nil, wantCode: 2, wantErr: "usage:"},
		{name: "unknown subcommand prints usage", args: []string{"bogus"}, wantCode: 2, wantErr: "unknown subcommand"},
		{name: "hook rejects extra args", args: []string{"hook", "foo"}, wantCode: 2, wantErr: "takes no arguments"},
		{name: "clear rejects extra args", args: []string{"clear", "foo"}, wantCode: 2, wantErr: "takes no arguments"},
		{name: "version rejects extra args", args: []string{"version", "foo"}, wantCode: 2, wantErr: "takes no arguments"},
		{name: "install rejects unknown flag", args: []string{"install", "--force"}, wantCode: 2, wantErr: "unexpected argument"},
		{name: "uninstall rejects unknown flag", args: []string{"uninstall", "--force"}, wantCode: 2, wantErr: "unexpected argument"},
		{name: "install rejects extra positional arg", args: []string{"install", "foo"}, wantCode: 2, wantErr: "unexpected argument"},
		{name: "install rejects duplicate dry-run", args: []string{"install", "--dry-run", "--dry-run"}, wantCode: 2, wantErr: "unexpected argument"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &fakePainter{}
			d, out, errBuf := newTestDeps(paintableEnv(), `{"hook_event_name":"Stop"}`, p, nil)

			code := run(tt.args, d)

			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if tt.wantOut != "" && !strings.Contains(out.String(), tt.wantOut) {
				t.Errorf("stdout = %q, want substring %q", out.String(), tt.wantOut)
			}
			if tt.wantErr != "" && !strings.Contains(errBuf.String(), tt.wantErr) {
				t.Errorf("stderr = %q, want substring %q", errBuf.String(), tt.wantErr)
			}
		})
	}
}

// initDeps wires deps for the init subcommand: a getenv pointing FLICK_CONFIG at
// the given path and the given stdin (unused by init).
func initDeps(configPath string) (deps, *bytes.Buffer, *bytes.Buffer) {
	var out, errBuf bytes.Buffer
	d := deps{
		getenv:     envFunc(map[string]string{"FLICK_CONFIG": configPath}),
		stdin:      strings.NewReader(""),
		stdout:     &out,
		stderr:     &errBuf,
		newPainter: func(func(string) string) (painter, error) { return &fakePainter{}, nil },
		executable: func() (string, error) { return "/opt/flick/flick", nil },
	}
	return d, &out, &errBuf
}

func TestRunInitWritesConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	d, out, errBuf := initDeps(path)

	if code := run([]string{"init"}, d); code != 0 {
		t.Fatalf("init exit code = %d, want 0 (stderr=%q)", code, errBuf.String())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config after init: %v", err)
	}
	if !strings.Contains(string(data), "theme: signal") {
		t.Errorf("config missing default theme:\n%s", data)
	}
	if !strings.Contains(string(data), "appearance: light") {
		t.Errorf("config missing default appearance:\n%s", data)
	}
	if !strings.Contains(out.String(), "wrote") {
		t.Errorf("init output missing confirmation:\n%s", out.String())
	}
}

func TestRunInitBakesFlagValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	d, _, errBuf := initDeps(path)

	if code := run([]string{"init", "--theme", "terra", "--appearance", "dark"}, d); code != 0 {
		t.Fatalf("init exit code = %d, want 0 (stderr=%q)", code, errBuf.String())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config after init: %v", err)
	}
	if !strings.Contains(string(data), "theme: terra") {
		t.Errorf("config missing chosen theme:\n%s", data)
	}
	if !strings.Contains(string(data), "appearance: dark") {
		t.Errorf("config missing chosen appearance:\n%s", data)
	}
}

func TestRunInitDryRunWritesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	d, out, _ := initDeps(path)

	if code := run([]string{"init", "--dry-run"}, d); code != 0 {
		t.Fatalf("init --dry-run exit code = %d, want 0", code)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("dry-run wrote config (err=%v), want no file", err)
	}
	if !strings.Contains(out.String(), "dry-run") {
		t.Errorf("dry-run output missing marker:\n%s", out.String())
	}
}

func TestRunInitExistingNoForceIsNoop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	const original = "theme: glacier\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatalf("seed config: %v", err)
	}

	d, out, _ := initDeps(path)
	if code := run([]string{"init"}, d); code != 0 {
		t.Fatalf("init over existing exit code = %d, want 0", code)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if string(data) != original {
		t.Errorf("init overwrote existing file without --force:\n%s", data)
	}
	if !strings.Contains(out.String(), "already exists") {
		t.Errorf("init output missing no-op notice:\n%s", out.String())
	}
}

func TestRunInitFlagErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "invalid theme", args: []string{"init", "--theme", "bogus"}},
		{name: "invalid appearance", args: []string{"init", "--appearance", "sepia"}},
		{name: "unknown flag", args: []string{"init", "--nope"}},
		{name: "extra positional arg", args: []string{"init", "foo"}},
		{name: "theme missing value", args: []string{"init", "--theme"}},
		{name: "empty theme value", args: []string{"init", "--theme", ""}},
		{name: "empty appearance value", args: []string{"init", "--appearance", ""}},
		{name: "duplicate dry-run", args: []string{"init", "--dry-run", "--dry-run"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			d, _, errBuf := initDeps(path)

			if code := run(tt.args, d); code != 2 {
				t.Fatalf("exit code = %d, want 2", code)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("misuse wrote a config file, want none")
			}
			if errBuf.Len() == 0 {
				t.Errorf("misuse produced no stderr message")
			}
		})
	}
}

// setupDeps wires deps for the install/uninstall subcommands: a fixed binary
// path and a getenv that points HOME at the given dir.
func setupDeps(home, binPath string) (deps, *bytes.Buffer, *bytes.Buffer) {
	var out, errBuf bytes.Buffer
	d := deps{
		getenv:     envFunc(map[string]string{"HOME": home}),
		stdin:      strings.NewReader(""),
		stdout:     &out,
		stderr:     &errBuf,
		newPainter: func(func(string) string) (painter, error) { return &fakePainter{}, nil },
		executable: func() (string, error) { return binPath, nil },
	}
	return d, &out, &errBuf
}

func TestRunInstallUninstall(t *testing.T) {
	home := t.TempDir()
	settings := filepath.Join(home, ".claude", "settings.json")
	const binPath = "/opt/flick/flick"

	// install writes the four hooks into a fresh settings.json.
	d, _, errBuf := setupDeps(home, binPath)
	if code := run([]string{"install"}, d); code != 0 {
		t.Fatalf("install exit code = %d, want 0 (stderr=%q)", code, errBuf.String())
	}
	data, err := os.ReadFile(settings)
	if err != nil {
		t.Fatalf("read settings after install: %v", err)
	}
	for _, ev := range []string{"UserPromptSubmit", "Stop", "SessionEnd", "Notification"} {
		if !strings.Contains(string(data), ev) {
			t.Errorf("settings missing %q hook:\n%s", ev, data)
		}
	}
	if !strings.Contains(string(data), binPath+" hook") {
		t.Errorf("settings missing absolute hook command %q:\n%s", binPath+" hook", data)
	}
	// The Notification hook must carry the permission_prompt matcher end-to-end,
	// so Install wires the matcher-only discrimination, not just the event names.
	if !strings.Contains(string(data), "permission_prompt") {
		t.Errorf("settings missing Notification permission_prompt matcher:\n%s", data)
	}

	// install is idempotent: re-running produces identical content.
	d, _, _ = setupDeps(home, binPath)
	if code := run([]string{"install"}, d); code != 0 {
		t.Fatalf("second install exit code = %d, want 0", code)
	}
	again, err := os.ReadFile(settings)
	if err != nil {
		t.Fatalf("read settings after second install: %v", err)
	}
	if string(again) != string(data) {
		t.Errorf("install not idempotent:\nfirst:\n%s\nsecond:\n%s", data, again)
	}

	// uninstall strips the flick hooks again.
	d, _, errBuf = setupDeps(home, binPath)
	if code := run([]string{"uninstall"}, d); code != 0 {
		t.Fatalf("uninstall exit code = %d, want 0 (stderr=%q)", code, errBuf.String())
	}
	after, err := os.ReadFile(settings)
	if err != nil {
		t.Fatalf("read settings after uninstall: %v", err)
	}
	if strings.Contains(string(after), binPath) {
		t.Errorf("uninstall left flick hook behind:\n%s", after)
	}
}

func TestRunInstallDryRunWritesNothing(t *testing.T) {
	home := t.TempDir()
	settings := filepath.Join(home, ".claude", "settings.json")

	d, out, _ := setupDeps(home, "/opt/flick/flick")
	if code := run([]string{"install", "--dry-run"}, d); code != 0 {
		t.Fatalf("install --dry-run exit code = %d, want 0", code)
	}
	if _, err := os.Stat(settings); !os.IsNotExist(err) {
		t.Errorf("dry-run wrote settings.json (err=%v), want no file", err)
	}
	if !strings.Contains(out.String(), "dry-run") {
		t.Errorf("dry-run output missing marker:\n%s", out.String())
	}
}

func TestRunInstallExecutableErrorExits1(t *testing.T) {
	var out, errBuf bytes.Buffer
	d := deps{
		getenv:     envFunc(map[string]string{"HOME": t.TempDir()}),
		stdin:      strings.NewReader(""),
		stdout:     &out,
		stderr:     &errBuf,
		newPainter: func(func(string) string) (painter, error) { return &fakePainter{}, nil },
		executable: func() (string, error) { return "", errors.New("no executable") },
	}

	if code := run([]string{"install"}, d); code != 1 {
		t.Fatalf("install with executable error exit code = %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "flick install:") {
		t.Errorf("stderr missing failure note:\n%s", errBuf.String())
	}
}
