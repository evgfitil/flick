package kitty

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeRunner records the argv of the last Run call and returns a canned result.
type fakeRunner struct {
	name string
	args []string
	out  []byte
	err  error
}

func (f *fakeRunner) Run(name string, args ...string) ([]byte, error) {
	f.name = name
	f.args = args
	return f.out, f.err
}

func TestSetTabColor(t *testing.T) {
	r := &fakeRunner{}
	c := NewClient("kitten", r)

	if err := c.SetTabColor(map[string]string{"inactive_bg": "#ff8800", "active_bg": "#22c55e"}); err != nil {
		t.Fatalf("SetTabColor: unexpected error: %v", err)
	}

	if r.name != "kitten" {
		t.Errorf("runner name = %q, want %q", r.name, "kitten")
	}

	// Keys are sorted, so active_bg precedes inactive_bg.
	want := []string{"@", "set-tab-color", "--self", "active_bg=#22c55e", "inactive_bg=#ff8800"}
	if !reflect.DeepEqual(r.args, want) {
		t.Errorf("argv = %v, want %v", r.args, want)
	}
}

func TestSetTabColorEmptyIsNoOp(t *testing.T) {
	r := &fakeRunner{}
	c := NewClient("kitten", r)

	if err := c.SetTabColor(nil); err != nil {
		t.Fatalf("SetTabColor(nil): unexpected error: %v", err)
	}
	if r.name != "" || r.args != nil {
		t.Errorf("expected no runner call, got name=%q args=%v", r.name, r.args)
	}
}

func TestReset(t *testing.T) {
	r := &fakeRunner{}
	c := NewClient("kitten", r)

	if err := c.Reset(); err != nil {
		t.Fatalf("Reset: unexpected error: %v", err)
	}

	want := []string{"@", "set-tab-color", "--self", "active_bg=NONE", "active_fg=NONE", "inactive_bg=NONE", "inactive_fg=NONE"}
	if !reflect.DeepEqual(r.args, want) {
		t.Errorf("argv = %v, want %v", r.args, want)
	}
}

func TestSetTabColorErrorPropagates(t *testing.T) {
	runErr := errors.New("exit status 1")
	r := &fakeRunner{out: []byte("no kitty"), err: runErr}
	c := NewClient("kitten", r)

	err := c.SetTabColor(map[string]string{"inactive_bg": "#fff"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, runErr) {
		t.Errorf("error chain lost: %v", err)
	}
}

// TestNilRunnerReturnsError verifies that a Client constructed with a nil
// Runner reports an error instead of panicking, so a misconstructed client
// still fails soft.
func TestNilRunnerReturnsError(t *testing.T) {
	c := NewClient("kitten", nil)

	if err := c.SetTabColor(map[string]string{"inactive_bg": "#fff"}); err == nil {
		t.Error("SetTabColor with nil runner: expected error, got nil")
	}
	if err := c.Reset(); err == nil {
		t.Error("Reset with nil runner: expected error, got nil")
	}
}

// TestExecRunnerRun exercises the real os/exec boundary: a successful command
// returns its combined output, and a missing binary returns a non-nil error.
func TestExecRunnerRun(t *testing.T) {
	out, err := (ExecRunner{}).Run("echo", "hi")
	if err != nil {
		t.Fatalf("Run(echo): unexpected error: %v", err)
	}
	if strings.TrimSpace(string(out)) != "hi" {
		t.Errorf("Run(echo) output = %q, want %q", out, "hi")
	}

	if _, err := (ExecRunner{}).Run("flick-no-such-binary-xyz"); err == nil {
		t.Error("Run(missing binary): expected error, got nil")
	}
}

func TestResolveKittenOverride(t *testing.T) {
	getenv := func(k string) string {
		if k == "FLICK_KITTEN" {
			return "/custom/kitten"
		}
		return ""
	}

	got, err := ResolveKitten(getenv)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "/custom/kitten" {
		t.Errorf("got %q, want %q", got, "/custom/kitten")
	}
}

func TestResolveKittenFromPATH(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "kitten")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake kitten: %v", err)
	}
	t.Setenv("PATH", dir)

	got, err := ResolveKitten(func(string) string { return "" })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != bin {
		t.Errorf("got %q, want %q", got, bin)
	}
}

func TestResolveKittenFromKnownPath(t *testing.T) {
	// Empty PATH so exec.LookPath fails and resolution falls through to the
	// known-path list.
	t.Setenv("PATH", "")

	dir := t.TempDir()
	known := filepath.Join(dir, "kitten")
	if err := os.WriteFile(known, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake kitten: %v", err)
	}

	orig := knownKittenPaths
	knownKittenPaths = []string{known}
	defer func() { knownKittenPaths = orig }()

	got, err := ResolveKitten(func(string) string { return "" })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != known {
		t.Errorf("got %q, want %q", got, known)
	}
}

func TestResolveKittenMissing(t *testing.T) {
	t.Setenv("PATH", "")

	orig := knownKittenPaths
	knownKittenPaths = []string{filepath.Join(t.TempDir(), "does-not-exist")}
	defer func() { knownKittenPaths = orig }()

	_, err := ResolveKitten(func(string) string { return "" })
	if !errors.Is(err, ErrKittenNotFound) {
		t.Errorf("got %v, want ErrKittenNotFound", err)
	}
}
