// Package kitty implements the transport that colors the current Kitty tab via
// the `kitten @` remote-control CLI.
package kitty

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
)

// ErrKittenNotFound is returned by ResolveKitten when no kitten binary can be
// located.
var ErrKittenNotFound = errors.New("kitty: kitten binary not found")

// knownKittenPaths lists the well-known kitten locations checked after PATH
// resolution fails. macOS ships kitten inside the app bundle.
var knownKittenPaths = []string{
	"/Applications/kitty.app/Contents/MacOS/kitten",
}

// Runner runs a command and returns its combined output. It is the seam that
// lets tests assert the exact argv without spawning kitten.
type Runner interface {
	Run(name string, args ...string) ([]byte, error)
}

// ExecRunner is the default Runner backed by os/exec.
type ExecRunner struct{}

// Run executes name with args and returns the combined stdout/stderr output.
func (ExecRunner) Run(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

// ResolveKitten locates the kitten binary using getenv for environment lookups:
// FLICK_KITTEN override → PATH → known kitty.app paths. It returns
// ErrKittenNotFound (wrapped) when none resolve.
func ResolveKitten(getenv func(string) string) (string, error) {
	if override := getenv("FLICK_KITTEN"); override != "" {
		return override, nil
	}

	if path, err := exec.LookPath("kitten"); err == nil {
		return path, nil
	}

	for _, p := range knownKittenPaths {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}

	return "", ErrKittenNotFound
}

// Client issues set-tab-color commands against the current Kitty tab through a
// Runner. The kitten binary is resolved once at construction time.
type Client struct {
	kitten string
	runner Runner
}

// NewClient returns a Client that invokes kitten via runner.
func NewClient(kitten string, runner Runner) *Client {
	return &Client{kitten: kitten, runner: runner}
}

// SetTabColor colors the current tab (--self) by setting each key=value pair
// from colors. Keys are sorted for a deterministic argv. An empty map is a
// no-op. A non-zero exit is wrapped as an error so callers can decide whether to
// fail soft.
func (c *Client) SetTabColor(colors map[string]string) error {
	if len(colors) == 0 {
		return nil
	}
	if c.runner == nil {
		return errors.New("kitty: client has no runner")
	}

	args := []string{"@", "set-tab-color", "--self"}
	args = append(args, colorArgs(colors)...)

	if out, err := c.runner.Run(c.kitten, args...); err != nil {
		return fmt.Errorf("kitty: set-tab-color failed: %w: %s", err, out)
	}
	return nil
}

// Reset reverts the current tab's four tab-color keys (active_fg, inactive_fg,
// active_bg, inactive_bg) to the theme default using the Kitty NONE sentinel.
func (c *Client) Reset() error {
	return c.SetTabColor(map[string]string{
		"active_fg":   "NONE",
		"inactive_fg": "NONE",
		"active_bg":   "NONE",
		"inactive_bg": "NONE",
	})
}

// colorArgs renders a color map as sorted key=value strings.
func colorArgs(colors map[string]string) []string {
	keys := make([]string, 0, len(colors))
	for k := range colors {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	args := make([]string, 0, len(keys))
	for _, k := range keys {
		args = append(args, k+"="+colors[k])
	}
	return args
}
