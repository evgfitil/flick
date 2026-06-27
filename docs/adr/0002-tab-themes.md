# 2. Tab themes

Date: 2026-06-25
Status: Accepted (amended 2026-06-27 — added `flick init` config scaffolding)

## Context

The MVP (ADR 0001) paints a single color per state and exposes only per-state
hex overrides via `FLICK_COLOR_WORKING` / `FLICK_COLOR_NEEDS_YOU` /
`FLICK_COLOR_DONE`. A visual design (`docs/design/tab_themes.html`) proposes a
richer model: named, coordinated **themes**, each defining three color slots per
state and a light/dark variant.

The design mockup and the engine diverge in two ways that had to be reconciled
before committing:

- **Color model.** The mockup gives every state three slots — `acc` (accent),
  `a_bg` (active-tab background), `i_bg` (inactive-tab background) — whereas the
  MVP paints one color into `inactive_bg` and `active_bg`.
- **State vocabulary.** The mockup labels states `работает` / `ждёт ответ` /
  `опрос` (working / waiting-for-answer / poll). It has no `done` state, and
  `опрос` has no trigger in the engine. The MVP states are `working` /
  `needs-you` / `done`. Distinguishing `ждёт ответ` from `опрос` would require
  inspecting the Notification free-text message, which ADR 0001 §3 forbids
  (discrimination is matcher-only).

The goal of this change is narrow: support themes, ship three static built-in
themes, and let the user pick one via configuration.

## Decision

1. **State re-skin, not a new state model.** The mockup labels are treated as
   illustrative. The three color slots map onto the existing states by position:
   slot 1 → `working`, slot 2 → `needs-you`, slot 3 (`опрос`) → `done`. The
   `event → state` mapping and the matcher-only Notification rule from ADR 0001
   are unchanged. `error` and a distinct `опрос` state are out of scope.

2. **Richer color model (`acc` / `a_bg` / `i_bg`).** A state's color becomes a
   triplet. `Colors(state)` now emits four Kitty keys instead of two:
   - `active_fg` = `acc`;
   - `inactive_fg` = `acc`;
   - `active_bg` = `a_bg`;
   - `inactive_bg` = `i_bg`.
   `clear` must reset **all four** keys to `NONE` (the MVP reset only the two
   `*_bg` keys; leaving the `*_fg` keys set would strand the accent color after a
   clear).

3. **Three static built-in themes**, each with a light and a dark variant. Hex
   values are taken verbatim from the design and embedded in code (see
   [Theme values](#theme-values)):
   - **Signal** — blue / amber / violet (classic signal colors);
   - **Terra** — sage / terracotta / plum (muted earthy triad);
   - **Glacier** — cyan / gold / indigo (cool, high-contrast triad).

4. **Configuration via a YAML file.** Selection lives in a config file, not only
   environment variables. The format is **YAML**.

   > This amends ADR 0001's "stdlib-only / zero-dep" constraint. YAML is not in
   > the standard library, so this adds the project's first third-party
   > dependency (`gopkg.in/yaml.v3`). The trade-off is accepted deliberately: the
   > MVP is in place, and a config file is the chosen extension point for future
   > custom themes; YAML was preferred over JSON for human ergonomics.

   File resolution (first hit wins):
   `$FLICK_CONFIG` → `$XDG_CONFIG_HOME/flick/config.yaml` →
   `~/.config/flick/config.yaml`.

   Schema (v1, minimal, with room to grow into custom themes later):

   ```yaml
   theme: signal       # signal | terra | glacier   (default: signal)
   appearance: light   # light | dark               (default: light)
   ```

5. **Resolution precedence (last writer wins).** built-in default
   (`signal` / `light`) → config file → environment. `FLICK_THEME` and
   `FLICK_APPEARANCE` are env shortcuts. The existing `FLICK_COLOR_*` variables
   are kept as an escape hatch: when set for a state they override that state's
   `a_bg` and `i_bg` with the single given color (preserving MVP behavior 1:1).

6. **Fail-soft preserved.** A missing config file uses the defaults; a malformed
   file, unknown theme, or unknown appearance falls back to the default and is
   logged via `flog` only when diagnostics are enabled. `hook` and `clear` always
   exit 0.

7. **Config scaffolding via `flick init` (amended 2026-06-27).** A `flick init`
   command writes a commented `config.yaml` template so the file need not be
   hand-created. It resolves the target path the same way loading does
   (`$FLICK_CONFIG` → `$XDG_CONFIG_HOME/flick/config.yaml` →
   `~/.config/flick/config.yaml`), creating parent directories. Optional
   `--theme` / `--appearance` flags bake chosen values in (validated against the
   built-in themes; an invalid value exits 2); otherwise the defaults
   (`signal`/`light`) are written. It is non-destructive: an existing file is left
   untouched (exit 0 with a notice) unless `--force` is given, which takes a
   timestamped backup (`config.yaml.bak-<ts>`) before overwriting. It supports
   `--dry-run` (print the path and contents, write nothing) and writes atomically
   (temp file + rename). Like `install` / `uninstall` it is a user-invoked setup
   command that may exit non-zero on a real failure but never leaves a partial
   file. Validation lives in `cmd/flick` (using the `state` predicates) so
   `internal/config` stays independent of `internal/state`.

## Theme values

Slot order is `working` / `needs-you` / `done`. Format `acc` `a_bg` `i_bg`.

Dark variant:

| theme | working | needs-you | done |
|-------|---------|-----------|------|
| Signal | `#5fa3e6` `#354454` `#303a45` | `#ecb656` `#514837` `#413d34` | `#b08fe6` `#454054` `#3a3845` |
| Terra | `#6bb8a4` `#374846` `#323d3d` | `#e89669` `#50413b` `#413936` | `#b88cb6` `#463f4a` `#3b383f` |
| Glacier | `#52c4d4` `#324a50` `#2f3e43` | `#e6c45a` `#504a38` `#413e34` | `#8a8de6` `#3d3f54` `#363845` |

Light variant:

| theme | working | needs-you | done |
|-------|---------|-----------|------|
| Signal | `#3f8fd6` `#b9cbd8` `#cbd4d8` | `#e0a02e` `#ddcfb3` `#dcd5c5` | `#9670d6` `#cdc4d8` `#d4d0d8` |
| Terra | `#4f9d8a` `#bdcec7` `#ccd5cf` | `#d97b4f` `#dbc7ba` `#dcd1c9` | `#9d6b9b` `#cec3cb` `#d5d0d1` |
| Glacier | `#3aa9b8` `#b8d1d1` `#cad6d4` | `#d4a83a` `#dad1b5` `#dbd6c7` | `#6f72d4` `#c4c5d7` `#d0d0d8` |

## Consequences

Positive:

- Coordinated, named themes replace ad-hoc per-state hex tuning; the active and
  inactive tab are now visually distinct (`a_bg` vs `i_bg`) and carry an accent.
- The config file is the extension point for user-defined themes later; the
  schema reserves space for it.
- The `event → state` mapping and matcher-only rule stay untouched, so the change
  is confined to color resolution and a new config layer.

Negative / accepted:

- First third-party dependency (`gopkg.in/yaml.v3`), relaxing ADR 0001's
  zero-dep stance.
- The mockup's `опрос` label is reused for the `done` slot, so screenshots and
  code vocabulary differ; documented here to avoid confusion.

Deferred (out of scope):

- `error` state and a distinct `опрос` state (no trigger without violating the
  matcher-only rule).
- User-defined custom themes in the config file.
- Automatic light/dark detection from the terminal background (the hook cannot
  observe it; `appearance` is explicit).

## Alternatives considered

- **JSON config (stdlib, zero-dep).** Rejected by preference for YAML
  ergonomics; the MVP being already in place lowered the cost of taking a
  dependency.
- **Literal mockup state model (`работает` / `ждёт ответ` / `опрос`).** Rejected:
  it drops `done`, and separating `ждёт ответ` from `опрос` requires inspecting
  the Notification message, which ADR 0001 §3 forbids.
- **Keep the single-color model, theme only that one color.** Rejected: loses the
  accent and the active/inactive distinction the design is built around.
