# Install and distribution for flick

## Overview

Make `flick` easy to install and wire up. Two layers, per
`docs/adr/0003-install-and-distribution.md`:

- **Binary delivery** — a Homebrew tap (`brew install evgfitil/tap/flick`, macOS
  and Linux) and a Linux `curl | sh` installer, both fed by prebuilt release
  archives from GoReleaser.
- **Hook wiring** — a new `flick install` / `flick uninstall` command that
  idempotently registers the four Claude Code hooks in the global
  `~/.claude/settings.json`, because a package manager must not edit user config.

Problem it solves: today install is `go install` plus hand-editing
`settings.json` and `kitty.conf`. After this, a user installs from a package and
runs one command.

Integration: `flick install` writes the **absolute** binary path
(`os.Executable()`) into the hook commands, sidestepping the hook-environment
`PATH` problem. The release pipeline composes with the existing `ReadBuildInfo`
versioning (the `vX.Y.Z` tag flows into `flick version`).

## Context (from discovery)

- Files/components involved:
  - `cmd/flick/main.go` — `run(args, deps)` dispatches `hook` / `clear` /
    `version`; nullary subcommands reject extra args (exit 2). `deps` injects
    `getenv`, `stdin`, `stdout`, `stderr`, `newPainter`. New `install` /
    `uninstall` subcommands accept a `--dry-run` flag, so the arg-validation
    branch must special-case them.
  - `internal/install/` — new package (merge logic + file IO + kitty detection).
  - `internal/flog`, `internal/env` — existing helpers; `env`/`getenv` patterns
    are the model for dependency injection.
  - `~/.claude/settings.json` — target; hooks shape (verified against the live
    file): per event an array of `{ "matcher"?, "hooks": [{ "type": "command",
    "command": "<path> hook" }] }`; `Notification` uses `matcher:
    "permission_prompt"`, the other three have no matcher.
  - new repo-root files: `LICENSE`, `.goreleaser.yaml`, `install.sh`,
    `.github/workflows/release.yml`; `README.md` updated.
- Related patterns found:
  - dependency injection via `getenv func(string) string` and a `deps` struct;
    table-driven tests with fakes; real temp files/dirs used in `flog`/`config`
    tests (so install tests can point `HOME` at a temp dir).
  - fail-soft contract for `hook`/`clear`; `install`/`uninstall` are user-invoked
    setup commands, so they may exit non-zero on real failure (distinct from the
    runtime fail-soft path) — but must never leave a corrupted `settings.json`.
- Dependencies identified:
  - GoReleaser and a GitHub Actions runner (CI only, not a Go dependency);
    `HOMEBREW_TAP_GITHUB_TOKEN` repo secret scoped to `evgfitil/homebrew-tap`.
  - local verification tools `goreleaser` and `shellcheck` (optional; used to
    validate config and the script). `ralphex` v1.5.1 is installed.

## Development Approach

- **Testing approach**: Regular (code first, then tests in the same task),
  matching the colocated table-driven style.
- Complete each task fully before the next.
- **CRITICAL: every code task MUST include new/updated tests** (success and
  error/edge cases) as separate checklist items.
- **CRITICAL: all tests must pass before starting the next task.**
- **CRITICAL: update this plan when scope changes.**
- Run `go test ./...` after each change. `settings.json` mutation must be safe:
  back up before writing, never write partial/corrupt JSON.

## Testing Strategy

- **Unit tests**: required for every Go task (colocated `*_test.go`,
  table-driven). The merge/idempotency/uninstall logic is pure and gets the
  heaviest coverage; file IO is tested against a temp `HOME`.
- **E2E tests**: none (CLI hook tool). `cmd/flick/main_test.go` exercises the
  dispatcher end to end through fakes; extend it for the new subcommands.
- **Non-Go artifacts**: `.goreleaser.yaml` validated with `goreleaser check`;
  `install.sh` with `shellcheck` / `sh -n`; the workflow by YAML parse and review.
  These are verification steps, not Go tests; if a tool is absent, note it.
- Pre-commit gate before completion: `gofmt -l .`, `go vet ./...`,
  `golangci-lint run`, `go test ./... -cover`.

## Progress Tracking

- Mark completed items `[x]` immediately.
- `➕` for newly discovered tasks, `⚠️` for blockers.
- Keep the plan in sync with actual work.

## What Goes Where

- **Implementation Steps** (`[ ]`): code, config, scripts, tests, in-repo docs.
- **Post-Completion** (no checkboxes): the GitHub secret, cutting a tag,
  verifying the published formula, and real-machine install tests.

## Implementation Steps

### Task 1: settings.json hook model and pure merge/remove logic

- [x] add `internal/install/settings.go`: types mirroring the `settings.json`
  hook shape, preserving unknown fields (decode into a structure that round-trips
  unrelated keys/hooks untouched).
- [x] implement a pure `merge(existing, binPath) -> updated` that adds the four
  hooks (`UserPromptSubmit`/`Stop`/`SessionEnd` no matcher; `Notification` with
  `permission_prompt`), each running `"<binPath> hook"`, idempotently (update an
  existing flick hook in place, never duplicate).
- [x] implement a pure `remove(existing) -> updated` that strips flick hooks and
  prunes now-empty event arrays, leaving other hooks/keys intact.
- [x] write table-driven tests: empty config, config with unrelated hooks,
  re-running merge is a no-op, partial/old flick path gets updated, remove is the
  inverse and preserves foreign hooks.
- [x] run `go test ./...` — must pass before Task 2.

### Task 2: install/uninstall file IO (backup, dry-run, fail-soft)

- [x] add `internal/install/install.go` with an injectable seam (`getenv`,
  `executable func() (string, error)`, `stdout`/`stderr`) so the real `HOME` and
  binary are not touched in tests; resolve `~/.claude/settings.json` from `HOME`.
- [x] `Install`: read+parse settings (missing/empty → start from an empty
  config), merge, write a timestamped backup (`settings.json.bak-<ts>`) then the
  updated file atomically; on malformed JSON, fail without writing.
- [x] `Uninstall`: same IO contract, applying `remove`.
- [x] add `dryRun` mode: print a human-readable diff/summary to stdout and write
  nothing.
- [x] write tests against a temp `HOME`: creates hooks, is idempotent, backs up
  before overwrite, dry-run writes nothing, malformed JSON errors and leaves the
  file untouched, uninstall restores the prior shape.
- [x] run `go test ./...` — must pass before Task 3.

### Task 3: Kitty remote-control detection and snippet (print-only)

- [x] add a function that reports whether remote control looks live for the
  session (`KITTY_LISTEN_ON` present via injected `getenv`) and renders the
  `kitty.conf` snippet plus a short status line; it never edits `kitty.conf`.
- [x] call it from `Install` so the command prints the Kitty guidance after
  wiring the hooks.
- [x] write tests: snippet content stable; status reflects presence/absence of
  `KITTY_LISTEN_ON`.
- [x] run `go test ./...` — must pass before Task 4.

### Task 4: wire install/uninstall into the dispatcher

- [x] in `cmd/flick/main.go`, add `install` and `uninstall` cases calling the new
  package, threading `deps` (add an `executable` field defaulting to
  `os.Executable`).
- [x] adjust arg validation so `install`/`uninstall` accept an optional
  `--dry-run` flag while `hook`/`clear`/`version` stay strictly nullary; reject
  unknown flags/args (exit 2).
- [x] update `usage` text to list the new subcommands.
- [x] extend `cmd/flick/main_test.go`: `install`/`uninstall` happy path against a
  temp `HOME` (assert exit code and that hooks were written), `--dry-run` writes
  nothing, unknown flag exits 2.
- [x] run `go test ./...` — must pass before Task 5.

### Task 5: LICENSE (MIT)

- [x] add a `LICENSE` file with the MIT text and the correct copyright holder and
  year.
- [x] (no Go tests; this is a static file.)

### Task 6: GoReleaser configuration

- [x] add `.goreleaser.yaml`: builds for `darwin`/`linux` × `amd64`/`arm64`
  (CGO disabled, trimpath, version stamped via the module tag), `archives` (tar.gz)
  and `checksum` (`checksums.txt`), and a `brews` block targeting
  `evgfitil/homebrew-tap` with a `flick install` caveat and the MIT license.
- [x] validate with `goreleaser check` (note in the plan if `goreleaser` is not
  installed locally — it then runs in CI).
- ⚠️ scope change: GoReleaser 2.16 deprecated `brews` (binary-download
  formulae); used `homebrew_casks` instead so `goreleaser check` passes. Casks
  are macOS-only, so the tap covers macOS Homebrew and Linux users install via
  `install.sh` (Task 8) — the "macOS and Linux via brew" claim narrows to
  macOS-via-brew + Linux-via-installer. Casks carry no `license` stanza, so MIT
  lives in `LICENSE` and the GitHub Release rather than the cask. Added a
  post-install `xattr` hook to clear the Gatekeeper quarantine on the unsigned
  binary. `goreleaser` v2.16.0 is installed locally; `goreleaser check` passes.

### Task 7: release workflow

- [x] add `.github/workflows/release.yml` triggered on `v*` tags: checkout with
  full history/tags, set up Go, run `goreleaser release --clean` with
  `GITHUB_TOKEN` and `HOMEBREW_TAP_GITHUB_TOKEN` from secrets.
- [x] verify the YAML parses and references the documented secret names.

### Task 8: Linux installer script

- [x] add `install.sh`: detect OS/arch (map `uname` to the GoReleaser archive
  names), resolve the latest release, download the archive and `checksums.txt`,
  verify the SHA-256, install `flick` to `${PREFIX:-$HOME/.local/bin}`, and warn
  if that dir is not on `PATH`. Fail loudly on any step.
- [x] validate with `shellcheck install.sh` (or `sh -n` if shellcheck is absent)
  and a dry manual read-through of the download/verify path. Both `shellcheck`
  (v installed locally) and `sh -n` pass; two SC2016 infos are intentional
  literals (`$PATH` in the printed export hint and the `brew` backtick note) and
  carry inline `disable` directives.

### Task 9: README updates

- [x] replace the manual install/hook sections in `README.md` with: install via
  `brew install evgfitil/tap/flick` or the `curl | sh` installer, then
  `flick install`; document `flick install` / `flick uninstall` and `--dry-run`;
  keep the manual `settings.json` JSON as a "manual setup" fallback.
- [x] run `/mdlint` on `README.md`.

### Task 10: Verify acceptance criteria

- [x] verify all Overview requirements: brew + installer paths documented,
  `flick install`/`uninstall` work and are idempotent with backup + dry-run,
  kitty.conf is print-only, GoReleaser config and workflow present, MIT license.
- [x] verify edge cases: missing/empty/malformed `settings.json`, re-run
  idempotency, uninstall preserves foreign hooks, unknown flags exit 2.
- [x] run `go test ./... -cover`; coverage at least at the pre-change level.
- [x] run the gate: `gofmt -l .`, `go vet ./...`, `golangci-lint run`; plus
  `goreleaser check` and `shellcheck install.sh` where available.

### Task 11: Documentation

- [x] update `CLAUDE.md`: add `internal/install` to the layout, the
  `install`/`uninstall` subcommands, the release/packaging story, and a pointer to
  `docs/adr/0003-install-and-distribution.md`.
- [x] run `/mdlint` on changed Markdown (excluding Obsidian vault notes).

*Note: ralphex automatically moves completed plans to `docs/plans/completed/`.*

## Technical Details

- **Hook entry shape** written per event:
  `{ "hooks": [{ "type": "command", "command": "<abs-path>/flick hook" }] }`, with
  `"matcher": "permission_prompt"` added for `Notification`.
- **Binary path**: `os.Executable()` at install time → absolute path, robust to
  the hook environment's `PATH`.
- **Settings target**: `${HOME}/.claude/settings.json`; tests set `HOME` to a temp
  dir. Backups: `settings.json.bak-<unix-ts>` alongside the file.
- **Idempotency key**: an event's flick hook is one whose command ends in
  `flick hook` (basename match), so re-running updates the path in place.
- **Dispatcher**: `install`/`uninstall` parse a single optional `--dry-run`;
  anything else is exit 2, consistent with current misuse handling.
- **Release precedence**: GoReleaser stamps the version from the git tag; this is
  the same value `flick version` reports via `ReadBuildInfo`.
- **Package boundaries**: `internal/install` owns settings/kitty logic;
  `cmd/flick` wires it, mirroring how `config`/`state` are wired.

## Post-Completion

*Manual / external — no checkboxes.*

**External system updates**:

- create the `HOMEBREW_TAP_GITHUB_TOKEN` repo secret (scoped to
  `evgfitil/homebrew-tap`) before the first tagged release.
- cut the release: tag `v0.1.0` on `main` and push `--tags`; confirm the workflow
  publishes the GitHub Release and bumps the formula in the tap.

**Manual verification**:

- on a clean macOS box: `brew install evgfitil/tap/flick` → `flick install` →
  confirm hooks land in `~/.claude/settings.json` and a Kitty session paints.
- on Linux: run `install.sh`, confirm the checksum check and `~/.local/bin`
  install, then `flick install`.
- run `flick uninstall` and confirm `settings.json` returns to its prior shape
  with foreign hooks intact.
