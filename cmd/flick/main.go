// Command flick is a Claude Code hook that colors the current Kitty terminal
// tab according to session state. It dispatches on a subcommand:
//
//	flick hook      read a hook event on stdin and paint the tab
//	flick clear     reset the tab color to the Kitty default
//	flick init      scaffold a commented config.yaml
//	flick install   register flick's hooks in ~/.claude/settings.json
//	flick uninstall remove flick's hooks from ~/.claude/settings.json
//	flick version   print the flick version
//
// The hook and clear subcommands are fail-soft: on a guard failure or any
// error they log (when diagnostics are enabled) and exit 0, so flick never
// disrupts a Claude Code session. The install and uninstall subcommands are
// user-invoked setup commands and may exit non-zero on a real failure.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/evgfitil/flick/internal/config"
	"github.com/evgfitil/flick/internal/env"
	"github.com/evgfitil/flick/internal/event"
	"github.com/evgfitil/flick/internal/flog"
	"github.com/evgfitil/flick/internal/install"
	"github.com/evgfitil/flick/internal/kitty"
	"github.com/evgfitil/flick/internal/state"
)

// buildVersion reports the flick version. When installed from a tagged module
// (go install ...@vX.Y.Z) it is the module version; for a local build it falls
// back to a "dev" string enriched with the VCS revision (and "-dirty" when the
// working tree had uncommitted changes).
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}

	var revision string
	var modified bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if revision == "" {
		return "dev"
	}
	if len(revision) > 12 {
		revision = revision[:12]
	}
	if modified {
		revision += "-dirty"
	}
	return "dev+" + revision
}

type painter interface {
	SetTabColor(colors map[string]string) error
	Reset() error
}

// deps bundles the injectable dependencies of the orchestration so hook and
// clear can be tested without touching the real environment, stdin, or kitten.
type deps struct {
	getenv func(string) string
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	// newPainter resolves and constructs the Kitty transport. It returns an
	// error when kitten cannot be located so callers can fail soft.
	newPainter func(getenv func(string) string) (painter, error)
	// executable resolves flick's absolute path; install writes it into the hook
	// commands so they work regardless of the hook environment's PATH.
	executable func() (string, error)
}

func main() {
	d := deps{
		getenv:     os.Getenv,
		stdin:      os.Stdin,
		stdout:     os.Stdout,
		stderr:     os.Stderr,
		newPainter: defaultPainter,
		executable: os.Executable,
	}
	os.Exit(run(os.Args[1:], d))
}

// defaultPainter resolves kitten from the environment and returns a real Kitty
// client backed by the exec runner.
func defaultPainter(getenv func(string) string) (painter, error) {
	kitten, err := kitty.ResolveKitten(getenv)
	if err != nil {
		return nil, err
	}
	return kitty.NewClient(kitten, kitty.ExecRunner{}), nil
}

// run dispatches on the subcommand and returns the process exit code. The hook
// and clear subcommands always return 0 (fail-soft); version returns 0; an
// unknown or missing subcommand prints usage and returns 2.
func run(args []string, d deps) int {
	if len(args) == 0 {
		usage(d.stderr)
		return 2
	}

	// hook/clear/version are strictly nullary; install/uninstall accept a single
	// optional --dry-run flag. Reject anything else at the dispatch layer (exit 2)
	// rather than silently accepting it, mirroring the unknown subcommand path.
	// This is CLI-misuse validation, distinct from the always-exit-0 fail-soft
	// contract that governs runtime operation failures.
	switch args[0] {
	case "hook", "clear", "version":
		if len(args) > 1 {
			_, _ = fmt.Fprintf(d.stderr, "flick: %s takes no arguments\n", args[0])
			usage(d.stderr)
			return 2
		}
	}

	switch args[0] {
	case "hook":
		runHook(d)
		return 0
	case "clear":
		runClear(d)
		return 0
	case "install", "uninstall":
		return runSetup(args[0], args[1:], d)
	case "init":
		return runInit(args[1:], d)
	case "version":
		_, _ = fmt.Fprintln(d.stdout, buildVersion())
		return 0
	default:
		_, _ = fmt.Fprintf(d.stderr, "flick: unknown subcommand %q\n", args[0])
		usage(d.stderr)
		return 2
	}
}

// runSetup parses the optional --dry-run flag and runs install or uninstall,
// returning the process exit code. Unknown flags or extra arguments are CLI
// misuse and exit 2; a real install/uninstall failure exits 1.
func runSetup(action string, rest []string, d deps) int {
	dryRun := false
	for _, a := range rest {
		if a == "--dry-run" && !dryRun {
			dryRun = true
			continue
		}
		_, _ = fmt.Fprintf(d.stderr, "flick: %s: unexpected argument %q\n", action, a)
		usage(d.stderr)
		return 2
	}

	o := install.Options{
		Getenv:     d.getenv,
		Executable: d.executable,
		Stdout:     d.stdout,
		Stderr:     d.stderr,
		DryRun:     dryRun,
	}

	var err error
	if action == "install" {
		err = install.Install(o)
	} else {
		err = install.Uninstall(o)
	}
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "flick %s: %v\n", action, err)
		return 1
	}
	return 0
}

// runInit parses the init flags (--theme, --appearance, --force, --dry-run) and
// scaffolds a config.yaml via config.Init. Unknown flags, repeated flags, a
// flag missing its value, or an extra positional argument are CLI misuse and
// exit 2; an invalid --theme/--appearance value also exits 2 (validated here so
// internal/config stays independent of internal/state). A real write failure
// exits 1; success or an existing-file no-op exits 0.
func runInit(rest []string, d deps) int {
	var theme, appearance string
	var force, dryRun bool
	themeSet, appearanceSet := false, false

	for i := 0; i < len(rest); i++ {
		a := rest[i]
		switch {
		case a == "--force" && !force:
			force = true
		case a == "--dry-run" && !dryRun:
			dryRun = true
		case a == "--theme" && !themeSet:
			if i+1 >= len(rest) {
				return initMisuse(d, "--theme requires a value")
			}
			i++
			theme, themeSet = rest[i], true
		case a == "--appearance" && !appearanceSet:
			if i+1 >= len(rest) {
				return initMisuse(d, "--appearance requires a value")
			}
			i++
			appearance, appearanceSet = rest[i], true
		default:
			return initMisuse(d, fmt.Sprintf("unexpected argument %q", a))
		}
	}

	if themeSet && !state.ValidTheme(theme) {
		return initMisuse(d, fmt.Sprintf("invalid theme %q", theme))
	}
	if appearanceSet && !state.ValidAppearance(appearance) {
		return initMisuse(d, fmt.Sprintf("invalid appearance %q", appearance))
	}

	o := config.InitOptions{
		Getenv:     d.getenv,
		Stdout:     d.stdout,
		Stderr:     d.stderr,
		Theme:      theme,
		Appearance: appearance,
		Force:      force,
		DryRun:     dryRun,
	}
	if err := config.Init(o); err != nil {
		_, _ = fmt.Fprintf(d.stderr, "flick init: %v\n", err)
		return 1
	}
	return 0
}

// initMisuse reports a CLI-misuse error for init, prints usage, and returns the
// exit-2 code.
func initMisuse(d deps, msg string) int {
	_, _ = fmt.Fprintf(d.stderr, "flick: init: %s\n", msg)
	usage(d.stderr)
	return 2
}

// runHook reads a hook event from stdin, maps it to a tab state, and paints the
// Kitty tab. Every failure path logs (when enabled) and returns without error:
// the hook must never disrupt Claude.
func runHook(d deps) {
	log := flog.New(d.getenv)

	if !env.CanPaint(d.getenv) {
		log.Logf("hook: guard failed, not in an addressable Kitty tab; no-op")
		return
	}

	e, err := event.Parse(d.stdin)
	if err != nil {
		log.Logf("hook: parse failed: %v", err)
		return
	}

	s := state.FromEvent(e)
	log.Logf("hook: event=%q state=%s", e.HookEventName, s)
	if s == state.Ignore {
		return
	}

	cfg, err := config.Load(d.getenv)
	if err != nil {
		log.Logf("hook: config load failed, using defaults: %v", err)
	}
	if !state.ValidTheme(cfg.Theme) {
		log.Logf("hook: unknown theme %q, falling back to default", cfg.Theme)
	}
	if !state.ValidAppearance(cfg.Appearance) {
		log.Logf("hook: unknown appearance %q, falling back to default", cfg.Appearance)
	}

	colors, ok := state.ResolvePalette(d.getenv, cfg.Theme, cfg.Appearance).Colors(s)
	if !ok {
		return
	}

	p, err := d.newPainter(d.getenv)
	if err != nil {
		log.Logf("hook: kitten unavailable: %v", err)
		return
	}

	if err := p.SetTabColor(colors); err != nil {
		log.Logf("hook: set-tab-color failed: %v", err)
	}
}

// runClear resets the current Kitty tab color. Like runHook it is fail-soft and
// returns without error on any failure.
func runClear(d deps) {
	log := flog.New(d.getenv)

	if !env.CanPaint(d.getenv) {
		log.Logf("clear: guard failed, not in an addressable Kitty tab; no-op")
		return
	}

	p, err := d.newPainter(d.getenv)
	if err != nil {
		log.Logf("clear: kitten unavailable: %v", err)
		return
	}

	if err := p.Reset(); err != nil {
		log.Logf("clear: reset failed: %v", err)
	}
}

// usage prints the subcommand summary to w.
func usage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "usage: flick <hook|clear|init|install|uninstall|version>")
	_, _ = fmt.Fprintln(w, "       install/uninstall accept an optional --dry-run flag")
	_, _ = fmt.Fprintln(w, "       init accepts --theme, --appearance, --force, --dry-run")
}
