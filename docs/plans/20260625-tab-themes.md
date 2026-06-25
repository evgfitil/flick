# Tab themes for flick

## Overview

Add theme support to `flick`: three static built-in themes (Signal, Terra,
Glacier), each with a light and a dark variant, selectable through a YAML config
file. The existing states (`working` / `needs-you` / `done`) are re-skinned with
a richer per-state color model — `acc` / `a_bg` / `i_bg` — mapped onto four Kitty
tab-color keys. Decisions are fixed in `docs/adr/0002-tab-themes.md`.

Problem it solves: today flick paints a single color per state and exposes only
ad-hoc per-state hex overrides. Themes give coordinated, named palettes with a
visible active/inactive distinction and an accent, picked once via config.

Integration: the `event → state` mapping and the matcher-only Notification rule
(ADR 0001) are untouched. The change is confined to color resolution, the Kitty
reset path, and a new config layer wired in at `cmd/flick`.

## Context (from discovery)

- Files/components involved:
  - `internal/state/palette.go` — `Palette{Working,NeedsYou,Done string}`,
    `DefaultPalette`, `LoadPalette(getenv)`, `Colors(s) (map[string]string,bool)`
    returns `{inactive_bg, active_bg}` (palette.go:54-70); `isValidColor` helper.
  - `internal/state/state.go` — `State` enum + `FromEvent` (unchanged).
  - `internal/state/themes.go` — new.
  - `internal/config/` — new package.
  - `internal/kitty/kitty.go` — `SetTabColor(map[string]string)` accepts an
    arbitrary key→value map (kitty.go:74-89), so new keys need no transport
    change; `Reset()` hardcodes only `{inactive_bg:NONE, active_bg:NONE}`
    (kitty.go:93-98) and MUST be extended to four keys.
  - `cmd/flick/main.go` — `deps` struct, `painter` interface
    (`SetTabColor`, `Reset`), `runHook` calls
    `state.LoadPalette(d.getenv).Colors(s)` (main.go:127) then `p.SetTabColor`;
    `runClear` calls `p.Reset()` (main.go:159); `flog.New(d.getenv)` for
    diagnostics.
  - `internal/flog` — `New(getenv) *Logger`, `Logf(format, args...)`, no-op when
    disabled.
  - `internal/env` — `CanPaint(getenv) bool` (unchanged).
- Related patterns found:
  - Dependency injection via `getenv func(string) string` and the `deps` struct;
    consumer-side interfaces (`painter`, `Runner`).
  - Table-driven tests with fakes that record calls (`fakePainter.setColors`,
    `fakeRunner.args`); env faked via `envFunc(map)`; real temp files used in
    `flog` tests (so config tests can write real temp YAML).
- Dependencies identified:
  - New third-party dependency `gopkg.in/yaml.v3` (first in the project; amends
    ADR 0001 zero-dep — recorded in ADR 0002). Go 1.26, `ralphex` v1.5.1
    installed.

## Development Approach

- **Testing approach**: Regular (code first, then tests within the same task),
  matching the existing colocated table-driven style.
- Complete each task fully before moving to the next.
- Make small, focused changes.
- **CRITICAL: every task MUST include new/updated tests** for code changes in
  that task (success and error/edge scenarios), as separate checklist items.
- **CRITICAL: all tests must pass before starting the next task.**
- **CRITICAL: update this plan file when scope changes during implementation.**
- Run `go test ./...` after each change. Keep the fail-soft contract: `hook` and
  `clear` always exit 0.
- Maintain backward compatibility for `FLICK_COLOR_*`.

## Testing Strategy

- **Unit tests**: required for every task (colocated `*_test.go`, table-driven).
- **E2E tests**: none — `flick` is a CLI hook with no UI test harness. The
  closest to integration is `cmd/flick/main_test.go` exercising `runHook` /
  `runClear` end to end through fakes; extend it instead of adding a new harness.
- Pre-commit gate to satisfy before completion: `gofmt -l .`, `go vet ./...`,
  `golangci-lint run`, `go test ./... -cover`.

## Progress Tracking

- Mark completed items with `[x]` immediately when done.
- Add newly discovered tasks with ➕ prefix.
- Document issues/blockers with ⚠️ prefix.
- Update the plan if implementation deviates from scope.

## What Goes Where

- **Implementation Steps** (`[ ]`): code, tests, in-repo docs.
- **Post-Completion** (no checkboxes): manual verification in a real Kitty
  session, writing a user-facing sample config.

## Implementation Steps

### Task 1: Richer per-state color model and four-key reset

- [x] add `StateColors{Accent, ActiveBg, InactiveBg string}` in
  `internal/state/palette.go` and change `Palette` to hold a `StateColors` for
  `Working` / `NeedsYou` / `Done`.
- [x] rewrite `Colors(s)` to emit four Kitty keys — `active_fg=acc`,
  `inactive_fg=acc`, `active_bg=a_bg`, `inactive_bg=i_bg`; `Clear` returns all
  four set to `NONE`; `Ignore` still returns `nil,false`.
- [x] keep `DefaultPalette()` compiling with a temporary inline palette (will be
  repointed to Signal/light in Task 2); preserve `isValidColor`.
- [x] extend `internal/kitty/kitty.go` `Reset()` to reset all four keys
  (`active_fg`, `inactive_fg`, `active_bg`, `inactive_bg`) to `NONE`.
- [x] update `internal/state/palette_test.go` to assert the four keys per state
  and four `NONE` keys for `Clear` (success + `Ignore` no-paint case).
- [x] update `internal/kitty/kitty_test.go` `Reset` argv expectation to four
  sorted keys.
- [x] run `go test ./...` — must pass before Task 2.

### Task 2: Built-in themes registry and palette resolution

- [x] add `internal/state/themes.go` with a `Theme{Name string; Light, Dark
  Palette}` and a registry for `signal` / `terra` / `glacier` using the verified
  hex values from ADR 0002 (slot order working / needs-you / done).
- [x] add lookup helpers: `ThemeByName(name) (Theme, bool)`,
  `(Theme).Variant(appearance string) Palette`, and validation predicates
  (`ValidTheme`, `ValidAppearance`) for the caller to log unknown values.
- [x] repoint `DefaultPalette()` to Signal/light (the new built-in default per
  ADR 0002).
- [x] add `ResolvePalette(getenv func(string) string, theme, appearance string)
  Palette`: resolve theme+variant (fall back to Signal/light on unknown), then
  apply the `FLICK_COLOR_WORKING/NEEDS_YOU/DONE` escape hatch overriding each
  state's `ActiveBg` and `InactiveBg` with the single given color (accent kept).
- [x] write `internal/state/themes_test.go`: every theme/variant exposes the
  exact ADR hex; `ResolvePalette` returns the right variant; unknown
  theme/appearance falls back to Signal/light; `FLICK_COLOR_*` overrides bg only.
- [x] run `go test ./...` — must pass before Task 3.

### Task 3: YAML config package

- [x] add the dependency: `go get gopkg.in/yaml.v3` (updates `go.mod`/`go.sum`).
- [x] add `internal/config/config.go` with `Config{Theme, Appearance string}`
  and `Load(getenv func(string) string) (Config, error)`: start from defaults
  (`theme=signal`, `appearance=light`), overlay the YAML file, then overlay the
  `FLICK_THEME` / `FLICK_APPEARANCE` env shortcuts (env wins).
- [x] implement path resolution (first existing wins): `$FLICK_CONFIG` →
  `$XDG_CONFIG_HOME/flick/config.yaml` → `$HOME/.config/flick/config.yaml`;
  missing file is not an error (returns defaults).
- [x] make it fail-soft: a malformed file returns the default-filled `Config`
  plus a non-nil error for the caller to log; never panic.
- [x] write `internal/config/config_test.go`: temp YAML via `FLICK_CONFIG`;
  XDG/HOME path resolution; missing file → defaults; malformed YAML → defaults +
  error; `FLICK_THEME`/`FLICK_APPEARANCE` precedence over file.
- [x] run `go test ./...` — must pass before Task 4.

### Task 4: Wire config and themes into the orchestrator

- [ ] in `cmd/flick/main.go` `runHook`, replace
  `state.LoadPalette(d.getenv)` with: `cfg, err := config.Load(d.getenv)`
  (log `err` via `flog` when set), then
  `state.ResolvePalette(d.getenv, cfg.Theme, cfg.Appearance).Colors(s)`.
- [ ] log unknown theme/appearance via `flog` using the `ValidTheme` /
  `ValidAppearance` predicates before falling back.
- [ ] confirm `runClear` needs no change beyond Task 1's four-key `Reset()`.
- [ ] remove the now-unused `state.LoadPalette` (or keep only if still
  referenced; prefer deletion to avoid two color paths) and adjust callers.
- [ ] update `cmd/flick/main_test.go`: assert the resolved theme colors
  (default Signal/light) across events, the four keys, config-file selection of a
  theme, and `FLICK_THEME` override; keep the fail-soft assertions.
- [ ] run `go test ./...` — must pass before Task 5.

### Task 5: Verify acceptance criteria

- [ ] verify all Overview requirements: three themes, light/dark, YAML config,
  four-key paint, four-key clear, `FLICK_COLOR_*` still works, fail-soft intact.
- [ ] verify edge cases: missing/malformed config, unknown theme/appearance,
  `Ignore` events, non-Kitty environment (`CanPaint` false → no-op).
- [ ] run full suite `go test ./... -cover`; verify coverage is at least at the
  pre-change level (project standard ~80%+).
- [ ] run the pre-commit gate: `gofmt -l .`, `go vet ./...`,
  `golangci-lint run` — all clean.

### Task 6: Documentation

- [ ] update the project `CLAUDE.md` (layout + Conventions) to mention
  `internal/config`, the YAML config file, theme/appearance selection, and the
  `FLICK_COLOR_*` escape hatch; note the new `gopkg.in/yaml.v3` dependency.
- [ ] add a documented sample `config.yaml` snippet (in `CLAUDE.md` or the ADR)
  showing `theme` and `appearance`.
- [ ] run `/mdlint` on any changed Markdown (excluding Obsidian vault notes).

*Note: ralphex automatically moves completed plans to `docs/plans/completed/`.*

## Technical Details

- **Color slot → Kitty key mapping**: `acc → active_fg & inactive_fg`,
  `a_bg → active_bg`, `i_bg → inactive_bg`. `clear` / `Reset` → all four `NONE`.
- **`StateColors`**: `{Accent, ActiveBg, InactiveBg string}`. `Palette` = these
  for `Working`, `NeedsYou`, `Done`. A `Theme` bundles a `Light` and a `Dark`
  `Palette`.
- **Resolution precedence** (last wins):
  built-in default (`signal`/`light`) → YAML file → `FLICK_THEME` /
  `FLICK_APPEARANCE` env (handled in `config.Load`) → `FLICK_COLOR_*` per-state
  bg override (handled in `state.ResolvePalette`).
- **Config schema (v1)**:

  ```yaml
  theme: signal       # signal | terra | glacier   (default: signal)
  appearance: light   # light | dark               (default: light)
  ```

- **Theme values**: source of truth is the tables in `docs/adr/0002-tab-themes.md`
  (dark and light variants for each of the three themes).
- **Package boundaries**: `internal/state` does not import `internal/config`;
  `cmd/flick` wires them. Keeps consumer-side interfaces and avoids a cycle.
- **Fail-soft**: `config.Load` and `ResolvePalette` never panic; bad input falls
  back to defaults; `runHook` / `runClear` always exit 0; diagnostics only via
  `flog` when `FLICK_DEBUG=1` / `FLICK_LOG` is set.

## Post-Completion

*Items requiring manual intervention or external systems — informational only.*

**Manual verification**:

- In a real Kitty session, exercise each theme and both appearances via a
  `config.yaml` and via `FLICK_THEME` / `FLICK_APPEARANCE`; confirm the active
  vs inactive tab differ and the accent (tab title) is legible on each `a_bg`.
- Trigger `working` / `needs-you` / `done` through an actual Claude Code session
  and confirm `flick clear` fully reverts all four keys (no stranded accent).
- Sanity-check `FLICK_COLOR_*` still overrides background as before.

**External system updates**:

- None. `flick` is a standalone hook binary; no consuming projects.
