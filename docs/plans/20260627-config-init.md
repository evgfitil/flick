# flick init — config scaffolding

## Overview

Add a `flick init` command that writes a commented `config.yaml` so users do not
hand-create it. Decision recorded in `docs/adr/0002-tab-themes.md` (point 7,
amended 2026-06-27).

**Branch: execute on the existing `install-and-distribution` branch — do not
create a new branch.** This work continues the install/distribution feature set
already on that branch.

Behavior:

- resolves the **target path** the way loading does, but to the first
  *configured* destination even when absent: `$FLICK_CONFIG` →
  `$XDG_CONFIG_HOME/flick/config.yaml` → `~/.config/flick/config.yaml`; creates
  parent directories;
- writes a commented template with `theme` / `appearance` (options + defaults in
  comments). `--theme` / `--appearance` bake chosen values in (validated against
  the built-in themes; invalid → exit 2); otherwise defaults `signal`/`light`;
- **non-destructive**: an existing file is left untouched (exit 0 with a notice)
  unless `--force`, which takes a timestamped backup (`config.yaml.bak-<ts>`)
  before overwriting;
- `--dry-run` prints the path and contents, writes nothing;
- writes **atomically** (temp file in the same dir + `os.Rename`) — never a
  partial file. Like `install` / `uninstall` it is user-invoked: it may exit
  non-zero on a real failure but never leaves a corrupt file.

Integrates with the existing `internal/config` (load path resolution, defaults)
and the `cmd/flick` dispatcher (alongside `install` / `uninstall`).

## Context (from discovery)

- Files/components involved:
  - `internal/config/config.go` — has `Config{Theme, Appearance}`, defaults
    `signal`/`light`, and `configPath(getenv)` which returns the first
    **existing** path (empty when none exists). `init` needs a separate resolver
    that returns the first **configured** destination even when absent.
  - `cmd/flick/main.go` — `run(args, deps)` dispatches `hook`/`clear`/`version`
    (nullary) and `install`/`uninstall` via `runSetup` (parses a lone
    `--dry-run`). `deps` injects `getenv`, `stdin`, `stdout`, `stderr`,
    `newPainter`, `executable`. `init` adds a subcommand with more flags.
  - `internal/state` — `ValidTheme` / `ValidAppearance` predicates for validating
    `--theme` / `--appearance` (used from `cmd/flick`, not from `internal/config`).
  - `README.md`, `CLAUDE.md` — user/maintainer docs.
- Related patterns found:
  - dependency injection via `getenv func(string) string` and a `deps`/Options
    struct; table-driven tests with temp `HOME` (as in `internal/install`,
    `internal/flog`); atomic-write + timestamped-backup pattern already used by
    `internal/install` (`settings.json.bak-<ts>`) — mirror it.
  - `internal/install` is the closest template: an `Options` struct (getenv,
    stdout/stderr, dry-run) + a function that does IO, fully testable against a
    temp `HOME`.
- Dependencies identified: none new (`gopkg.in/yaml.v3` already present; the
  template is a plain string, no new deps). `ralphex` v1.5.1 installed.

## Development Approach

- **Testing approach**: Regular (code first, then tests within the same task),
  matching the colocated table-driven style.
- Complete each task fully before the next; small focused changes.
- **CRITICAL: every code task MUST include new/updated tests** (success and
  error/edge cases) as separate checklist items.
- **CRITICAL: all tests pass before the next task.**
- **CRITICAL: update this plan when scope changes.**
- Run `go test ./...` after each change. `init` must never leave a partial or
  corrupt config file (atomic write); `internal/config` must not import
  `internal/state`.

## Testing Strategy

- **Unit tests**: required per task (colocated `*_test.go`, table-driven). The
  path resolver and template renderer are pure and get the heaviest coverage; IO
  is tested against a temp `HOME` / `XDG_CONFIG_HOME` / `FLICK_CONFIG`.
- **E2E tests**: none (CLI tool). `cmd/flick/main_test.go` exercises the
  dispatcher end to end; extend it for `init`.
- Pre-commit gate before completion: `gofmt -l .`, `go vet ./...`,
  `golangci-lint run`, `go test ./... -cover`.

## Progress Tracking

- Mark completed items `[x]` immediately. `➕` for new tasks, `⚠️` for blockers.

## What Goes Where

- **Implementation Steps** (`[ ]`): code, tests, in-repo docs.
- **Post-Completion** (no checkboxes): manual `flick init` smoke test in a real
  shell.

## Implementation Steps

### Task 1: Target-path resolver and template renderer (pure)

- [x] add `targetPath(getenv func(string) string) string` to
  `internal/config/config.go`: first **configured** destination, existence not
  required — `$FLICK_CONFIG` (verbatim) → `$XDG_CONFIG_HOME/flick/config.yaml` →
  `$HOME/.config/flick/config.yaml`; empty string only when none is configured.
- [x] add a template renderer (e.g. `renderTemplate(theme, appearance string)
  string`) producing a commented `config.yaml` with `theme` / `appearance` set to
  the given values and option/default hints in comments.
- [x] write tests for `targetPath` (each source wins in order; absent file still
  returns the path; empty env → empty) and for `renderTemplate` (default
  signal/light and custom values appear; comments present).
- [x] run `go test ./...` — must pass before Task 2.

### Task 2: config.Init (atomic write, backup, dry-run, no-overwrite)

- [ ] add `InitOptions` (getenv, stdout, stderr, Theme, Appearance, Force,
  DryRun, and an injectable timestamp/clock for the backup suffix) and
  `Init(InitOptions) error` to `internal/config`.
- [ ] resolve the target path, create parent dirs; if the file exists and
  `!Force`, print `config already exists at <path>` and return nil (caller
  exits 0); on `Force`, write a timestamped backup `config.yaml.bak-<ts>` first.
- [ ] write the rendered template **atomically** (temp file in the same dir +
  `os.Rename`); on `DryRun`, print the path and the content and write nothing.
- [ ] write tests against a temp `HOME` / `XDG_CONFIG_HOME` / `FLICK_CONFIG`:
  creates the file (default and custom values), respects each path source,
  creates parent dirs, no-overwrite without `--force` leaves the file unchanged,
  `--force` backs up then overwrites, `--dry-run` writes nothing.
- [ ] run `go test ./...` — must pass before Task 3.

### Task 3: Wire `init` into the dispatcher

- [ ] in `cmd/flick/main.go`, add an `init` case parsing `--theme`,
  `--appearance`, `--force`, `--dry-run` (unknown flag / extra arg → exit 2,
  mirroring `runSetup`).
- [ ] validate `--theme` / `--appearance` via `state.ValidTheme` /
  `state.ValidAppearance` before calling `config.Init`; invalid value → exit 2
  with a message. Map a real `config.Init` failure → exit 1; success → exit 0.
- [ ] update the `usage` string to include `init`.
- [ ] extend `cmd/flick/main_test.go`: happy path writes to a temp `HOME`,
  `--dry-run` writes nothing, invalid `--theme`/`--appearance` exits 2, unknown
  flag exits 2, existing file without `--force` is a no-op (exit 0).
- [ ] run `go test ./...` — must pass before Task 4.

### Task 4: Documentation

- [ ] README: in **Configuration**, say the file can be created with
  `flick init` (point at it instead of hand-editing); add `flick init` to the
  **Commands** list; run `/mdlint` on README.
- [ ] CLAUDE.md: document the `init` subcommand and its semantics
  (template+flags, no-overwrite+`--force`+backup, dry-run, atomic write,
  user-invoked exit codes) alongside install/uninstall.

### Task 5: Verify acceptance criteria

- [ ] verify all Overview behavior: path resolution order, default + flag values,
  no-overwrite/`--force`/backup, `--dry-run`, atomic write, exit codes.
- [ ] confirm `internal/config` does not import `internal/state`.
- [ ] run `go test ./... -cover`; coverage at least at the pre-change level.
- [ ] run the gate: `gofmt -l .`, `go vet ./...`, `golangci-lint run` — clean.

## Technical Details

- **Template** (rendered, values substituted):

  ```yaml
  # flick configuration
  theme: signal       # signal | terra | glacier   (default: signal)
  appearance: light   # light | dark               (default: light)
  ```

- **Path resolution for writing**: first configured of `$FLICK_CONFIG` →
  `$XDG_CONFIG_HOME/flick/config.yaml` → `$HOME/.config/flick/config.yaml`
  (distinct from `configPath`, which requires existence).
- **Backup**: `config.yaml.bak-<unix-ts>` next to the file, only on `--force`.
- **Atomic write**: temp file in the destination dir, then `os.Rename`.
- **Validation boundary**: `cmd/flick` validates `--theme`/`--appearance` via the
  `state` predicates so `internal/config` stays independent of `internal/state`.
- **Exit codes**: success 0; existing file without `--force` 0 (no-op); CLI
  misuse (unknown flag / invalid value) 2; real write failure 1.

## Post-Completion

*Manual / external — no checkboxes.*

- Smoke test in a real shell: `flick init` into a temp `HOME`, inspect the file,
  re-run (no-op), `flick init --force` (backup + overwrite), `flick init
  --theme terra --appearance dark --dry-run` (prints, writes nothing).
