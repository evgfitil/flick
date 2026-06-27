# 3. Install and distribution

Date: 2026-06-25
Status: Accepted

## Context

Today installing `flick` is manual: `go install` the binary, then hand-edit
`~/.claude/settings.json` to register four hooks and `kitty.conf` to enable
remote control. ADR 0001 deferred a `flick install` command and packaging as
out-of-MVP. This ADR picks them up: the goal is that a user installs `flick` from
a package manager and reaches a working setup with one extra command.

The work splits into two independent layers:

- **Binary delivery** — getting the `flick` binary onto the machine (Homebrew on
  macOS, a shell installer on Linux).
- **Hook wiring** — registering the hooks in Claude Code's `settings.json`. This
  cannot be done by the package manager: a Homebrew formula must not modify user
  configuration outside its prefix (and post-install steps may be sandboxed), and
  a `curl | sh` installer editing a user's JSON config silently is hostile. So
  wiring is an explicit, idempotent command the user runs: `flick install`.

The owner already has a Homebrew tap repository at
`github.com/evgfitil/homebrew-tap`.

## Decision

1. **Two-layer model.** The package (brew formula or installer) delivers only the
   binary. A new `flick install` command performs hook wiring. The package's
   post-install message (brew caveat / installer output) tells the user to run
   `flick install`.

2. **`flick install` / `flick uninstall`.**
   - target the **global** `~/.claude/settings.json` (hooks are user-global, not
     per-project);
   - register four hooks: `UserPromptSubmit`, `Stop`, `SessionEnd` (no matcher)
     and `Notification` with the `permission_prompt` matcher, each running
     `flick hook`;
   - write the **absolute path** of the running binary (`os.Executable()`) as the
     hook command, not the bare name `flick`. The hook runs in Claude Code's
     environment, whose `PATH` may not include the package prefix (Homebrew) or
     `~/.local/bin` (installer); an absolute path removes that failure mode;
   - be **idempotent**: detect hooks already pointing at `flick` for each event
     and update in place rather than duplicating;
   - take a **timestamped backup** of `settings.json` before writing, and support
     `--dry-run` to print the intended change without touching the file;
   - `flick uninstall` removes the flick hooks (and prunes now-empty event
     arrays), leaving the rest of `settings.json` intact.
   - For Kitty, `install` is **print-only**: it detects whether remote control is
     live (e.g. `KITTY_LISTEN_ON` present in the session) and prints the
     `kitty.conf` snippet, but never edits `kitty.conf`. Enabling remote control
     widens a trust boundary (ADR 0001 Security) and stays the user's explicit
     decision.

3. **Release pipeline via GoReleaser.** A `.goreleaser.yaml` builds static
   binaries for `darwin` and `linux` on `amd64` and `arm64`, producing archives
   plus a `checksums.txt`. A GitHub Actions workflow triggered on `v*` tags runs
   GoReleaser, which creates the GitHub Release and **auto-publishes the cask**
   to `evgfitil/homebrew-tap` (the `homebrew_casks` block), authenticated with a
   repository secret (`FLICK_GORELEASER_TAP`, exposed to GoReleaser as the
   `HOMEBREW_TAP_GITHUB_TOKEN` env var) scoped to the tap repo. GoReleaser
   2.16 deprecated `brews`; the project uses `homebrew_casks`, which is macOS-only.
   Install on macOS: `brew install evgfitil/tap/flick`.

4. **Linux installer script.** Ship `install.sh` served over `curl -fsSL … | sh`.
   It detects OS/arch, downloads the matching archive from the latest GitHub
   Release, verifies it against `checksums.txt`, and installs to `~/.local/bin`
   (overridable via a prefix variable), warning if that directory is not on
   `PATH`. Because the Homebrew cask is macOS-only, this is the primary install
   path for Linux users.

5. **License: MIT.** Add a `LICENSE` file. Public distribution and the Homebrew
   formula audit both require an explicit license; its absence means "all rights
   reserved".

## Consequences

Positive:

- One-line install on macOS (`brew install evgfitil/tap/flick`) and Linux
  (`install.sh`), then a single `flick install` to wire the hooks.
- Tagging `vX.Y.Z` is the only release action; GoReleaser handles artifacts, the
  GitHub Release, and the cask bump. This composes with the versioning from
  the `ReadBuildInfo` change (the tag flows into `flick version`).
- `flick install` is the durable wiring path regardless of how the binary
  arrived, and `--dry-run` plus a backup make it safe to run.

Negative / accepted:

- New, higher-risk surface: `flick install` mutates a user's `settings.json`.
  Mitigated by idempotency, a timestamped backup, `--dry-run`, and tests over the
  merge logic (malformed/empty/existing-hooks cases).
- CI gains a secret (`FLICK_GORELEASER_TAP`) and a cross-repo dependency on
  the tap.
- More moving parts to maintain (GoReleaser config, a workflow, an installer
  script).

Deferred (out of scope):

- Native Linux packages (`.deb` / `.rpm` via GoReleaser nfpm).
- Windows / other terminals (flick targets Kitty).
- Auto-enabling Kitty remote control or editing `kitty.conf`.

## Alternatives considered

- **Homebrew post-install edits `settings.json`.** Rejected: violates Homebrew
  policy (no writes outside the prefix), post-install may be sandboxed, and it
  hides a config mutation from the user. The explicit `flick install` is safer and
  reusable by the Linux path.
- **Bare `flick` in the hook command.** Rejected: the hook's `PATH` may not
  include the install location, reproducing the silent no-op we already hit.
  `os.Executable()` writes a stable absolute path.
- **Build-from-source Homebrew formula (`depends_on go`).** Rejected: requires a
  Go toolchain and build time on the user's machine; prebuilt archives are the
  point of an easy path.
- **Manual formula updates in the tap.** Rejected: GoReleaser's auto-publish
  removes a per-release manual step.
- **Native distro packages now.** Deferred as YAGNI; `install.sh` plus brew cover
  Linux for v1.
