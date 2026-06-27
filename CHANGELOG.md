# Changelog

All notable changes to flick are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-06-27

The first release: the MVP, tab themes, install/distribution, and config
scaffolding.

### Added

- Color the current Kitty tab from Claude Code hooks across the
  working / needs-you / done states, addressed over `KITTY_LISTEN_ON` with
  `--self` (see `docs/adr/0001-flick-mvp-architecture.md`).
- `hook`, `clear`, and `version` subcommands; fail-soft contract (always exit 0
  on runtime failure); runtime guard requiring Kitty and refusing tmux/zellij.
- Tab themes: three built-in themes (`signal`, `terra`, `glacier`), each with a
  light and dark variant, selectable via a YAML config file at
  `~/.config/flick/config.yaml` (see `docs/adr/0002-tab-themes.md`).
- Per-state color model (accent plus active/inactive backgrounds) painting four
  Kitty tab-color keys (`active_fg`, `inactive_fg`, `active_bg`, `inactive_bg`);
  `clear` resets all four.
- `internal/config` package and the `FLICK_THEME` / `FLICK_APPEARANCE` env
  shortcuts; resolution precedence default → file → env → `FLICK_COLOR_*`.
- Opt-in diagnostics (`FLICK_DEBUG` / `FLICK_LOG`) and the `FLICK_COLOR_*`
  per-state overrides.
- `version` reports the module version when installed from a tag and a
  VCS-derived `dev` string for local builds.
- `flick install` / `flick uninstall` subcommands that idempotently register and
  remove flick's four Claude Code hooks in `~/.claude/settings.json`, writing the
  binary's absolute path, taking a timestamped backup before any write, and
  supporting `--dry-run` (see `docs/adr/0003-install-and-distribution.md`).
- `flick install` prints Kitty remote-control status and the `kitty.conf` snippet
  to enable it; it never edits `kitty.conf`.
- `flick init` subcommand that scaffolds a commented `config.yaml` to the first
  configured destination (`$FLICK_CONFIG` → `$XDG_CONFIG_HOME/flick` →
  `$HOME/.config/flick`), with `--theme` / `--appearance` to bake in values,
  `--force` (timestamped backup before overwrite), and `--dry-run`. Writes are
  atomic and non-destructive by default (see `docs/adr/0002-tab-themes.md`).
- Binary distribution: a Homebrew cask (`brew install evgfitil/tap/flick`, macOS)
  and a Linux `curl | sh` installer (`install.sh`) that verifies the release
  SHA-256 and honors `PREFIX` (install dir) and `VERSION` (pin a release tag).
- GoReleaser configuration and a tagged-release GitHub Actions workflow producing
  darwin/linux x amd64/arm64 archives plus `checksums.txt`.
- MIT `LICENSE`.

[Unreleased]: https://github.com/evgfitil/flick/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/evgfitil/flick/releases/tag/v0.1.0
