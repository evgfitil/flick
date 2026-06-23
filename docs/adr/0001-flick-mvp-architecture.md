# 1. flick MVP architecture

Date: 2026-06-23
Status: Accepted (revised after llm-council review, 2026-06-23)

## Context

`flick` signals the user through the Kitty terminal tab when a Claude Code
session changes state — most importantly when it finishes or is blocked and
needs the user. The name: a cat's tail *flick* (signal) plus *flicker* (the tab
effect).

Findings from `docs/RESEARCH.md` that constrain the design:

- Kitty has no native-language plugin ABI; in-process extensions are Python
  only. The integration therefore lives in a **Claude Code hook**, not inside
  Kitty.
- A tab's color is set externally via Kitty remote control
  (`kitten @ set-tab-color`). It requires `allow_remote_control` and a
  `listen_on` socket in `kitty.conf`.
- Claude Code hooks run **detached from the controlling TTY**, so writing OSC
  escapes to `/dev/tty` fails (ENXIO). Remote control over the socket avoids
  this.
- The exact use case (static tab colors driven by Claude hooks) is already
  solved by shell prior art; the unsolved differentiator is an animated
  *bounded pulse*, deferred to a later milestone.

## Decision

Build a single statically-linked **Go binary `flick`** with deliberately
minimal scope (option A, "Static MVP"). Several choices below were tightened
after the council review (see `docs/REVIEW-DECISIONS.tmp.md`).

1. **Entrypoints.** `flick hook` reads the hook event JSON from stdin and maps
   it to a tab state; `flick clear` resets the current tab to `NONE` (recovery
   from a stale color after a crash / kill / uninstall); `flick version`. One
   `hook` command is registered for all events.

2. **State model (sticky done).** `Stop` does **not** reset — it leaves a
   sticky signal so the user still sees it after returning from another tab:
   - `UserPromptSubmit` → **working** (supersedes any prior color = de-facto
     "user is back");
   - `Notification` (registered with the `permission_prompt` matcher) →
     **needs-you**;
   - `Stop` → **done (sticky)**;
   - `SessionEnd` → **clear** (`NONE`).
   Hard reset to `NONE` happens only on `SessionEnd` and `flick clear`.

3. **Defensive payload parsing.** Parse the full hook payload, not just
   `hook_event_name`. Unknown event names are an **explicit no-op** (never a
   reset). For `Notification`, additionally check the payload for a
   permission-prompt signal before setting needs-you (the settings.json matcher
   is the first filter, the payload check the second). `session_id` is parsed
   and carried (for logs / future multi-session logic) but drives no logic in
   the MVP. If no reliable Notification discriminator exists in the payload,
   fall back to matcher-only and document it.

4. **Transport: `exec kitten @ set-tab-color --self`.** Shell out to `kitten`
   (always present where Kitty runs) rather than reimplement the protocol;
   `--self` colors the tab of the window in `KITTY_WINDOW_ID`. The exec call is
   hidden behind an interface so a native socket transport can replace it later.
   If a verification spike shows `--self` misbehaves from a detached hook, fall
   back to resolving window→tab via `kitten @ ls` JSON and `--match id:<tabId>`.

5. **`kitten` discovery.** Resolve the binary via `FLICK_KITTEN` (explicit
   path) → `PATH` → known kitty.app locations
   (`/Applications/kitty.app/Contents/MacOS/kitten`, `~/.local/kitty.app/bin`).
   Unresolved → no-op + debug log.

6. **Fail-soft with runtime guards.** `flick` must never block or slow Claude:
   on any error it logs and exits 0. It is a silent no-op unless **both**
   `KITTY_WINDOW_ID` and `KITTY_LISTEN_ON` are present, and `$TMUX` / `$ZELLIJ`
   are **not** set (multiplexers address the host window, not the pane).

7. **Palette.** Defaults: working = blue, needs-you = amber, done = green;
   overridable via `FLICK_COLOR_WORKING` / `FLICK_COLOR_NEEDS_YOU` /
   `FLICK_COLOR_DONE`. Paint `inactive_bg` as the primary signal (visible from
   another tab); `active_bg` optional; `NONE` reverts.

8. **Opt-in diagnostics.** Fail-soft hides failures, so `FLICK_DEBUG=1` (or
   `FLICK_LOG=<path>`) writes diagnostics under `$XDG_STATE_HOME/flick/`; silent
   by default.

9. **Manual configuration.** Ship a documented `settings.json` and `kitty.conf`
   snippet; no `flick install` command yet.

## Security

Enabling Kitty remote control widens the trust boundary beyond tab coloring;
`exec kitten @` does not bypass this — it inherits Kitty's RC posture. The
kitty.conf snippet is therefore part of the security design, not boilerplate.

- **MVP default:** `allow_remote_control socket-only` with a user-scoped
  `listen_on unix:` socket at restrictive permissions. Document the trade-off
  explicitly (any process that can reach the socket gets full remote control).
- **Opt-in hardening (documented, automated later):** scope a token to only the
  one action —
  `allow_remote_control password` +
  `remote_control_password "<token>" set-tab-color`. Even if the token leaks,
  the capability is limited to recoloring tabs. `kitten @` auto-reads the token
  from `~/.config/kitty/rc-pass`, so `flick` needs no password handling. Cost:
  requires a Kitty restart, edits kitty.conf, and switches global RC to password
  for all tools. A future `flick install` can write an `include`d `flick.conf`
  plus a `0600` `rc-pass`.

## Consequences

Positive:

- A pre-implementation **spike** proves the riskiest unknowns first — that
  `--self` colors the correct tab under a detached TTY, that the env vars are
  present, and the real `Notification` payload shape — before any feature code.
- Immediately usable; the transport interface keeps the native-protocol upgrade
  cheap. Fail-soft guarantees `flick` can never break a Claude session.
- `flick clear` gives a recovery path independent of `SessionEnd`.

Limitations (accepted for MVP):

- **Last-writer-wins / no ordering guarantees.** Each event is a separate
  process; rapid sequences could leave the wrong final color. Intra-session
  events arrive serially (Claude waits for the hook), so this is unlikely in
  practice.
- **Multiple sessions sharing one tab** — unsupported (would fight over color).
- **tmux / zellij** — unsupported (no-op by design).

Deferred (out of MVP, YAGNI):

- Bounded pulse animation (detached child + PID file + cancel) — the
  differentiator — next milestone on top of the proven base.
- Focus-clear (reset on tab focus) via a small Python Kitty `watcher`.
- `flick install`, config file, multi-agent colors, native RC transport.

## Alternatives considered

- **Fork the shell prior art (`oleg-koval/kitty-agent-status`).** Rejected: our
  goal is the animated pulse, which it lacks; a single-maintainer shell repo is
  a thin dependency (council H2 = PARTIAL).
- **Kitty Python kitten / custom `tab_bar.py`.** Rejected: needs polling or
  output parsing, no access to Claude's structured events, hits the detached-TTY
  problem (council H1 = SUPPORT for hooks+remote-control).
- **Native RC protocol in MVP.** Deferred: more work (DCS framing, password
  auth) for no MVP benefit; `exec kitten @` is simpler and Kitty maintains the
  protocol.
- **Pulse in MVP (option B).** Rejected for v1: stacks process spawning, PID
  files and race/cleanup edge cases on top of unproven plumbing.
- **`--match id:$KITTY_WINDOW_ID` addressing.** Rejected: a window id is not a
  tab id; would miss or mis-target silently under fail-soft. Replaced by
  `--self` (+ `kitten @ ls` fallback).
