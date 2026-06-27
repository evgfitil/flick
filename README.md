# flick — Kitty tab status for Claude Code

`flick` is a single Go binary, registered as a Claude Code hook, that colors the
current [Kitty](https://sw.kovidgoyal.net/kitty/) terminal tab according to the
session state. It solves one problem: noticing when a Claude Code session is
waiting on you while you are looking at another tab.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/themes-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/images/themes-light.gif">
    <img alt="flick coloring Kitty tabs by Claude session state — working, needs-you, done — across the signal, terra and glacier themes" src="docs/images/themes-light.gif" width="760">
  </picture>
</p>

<p align="center"><sub>Three built-in themes (signal · terra · glacier), each in a light and dark variant.</sub></p>

`flick` paints static colors (no animation). Each session state gets a tinted
tab background plus a colored tab title, drawn from a built-in theme:

- working while the session is running;
- needs-you when the session is waiting on you (a permission prompt or other
  notification);
- done, sticky, when the session stops — the color persists after you switch
  tabs, so a finished session stays visible until you act;
- the next prompt supersedes the sticky color with the working color;
  `SessionEnd` and `flick clear` reset the tab to the Kitty default.

The exact colors come from the selected theme and appearance. `flick` ships
three themes — `signal`, `terra`, `glacier` — each with a `light` and `dark`
variant; the default is `signal`/`light`. See [Configuration](#configuration).

## Prerequisites

- **Kitty** with remote control enabled over a socket (configured in
  [Configure Kitty](#configure-kitty)).
- **Claude Code running inside a Kitty tab**, so the hook inherits
  `KITTY_WINDOW_ID` and `KITTY_LISTEN_ON`.
- **No tmux/zellij, one session per tab.** flick colors the current tab with
  `--self`; multiplexers break that addressing, and two sessions sharing a tab
  fight over the color.

Setup is three steps: install the binary, configure Kitty, and register the
Claude Code hooks with `flick install`. The Kitty socket must exist (restart
Kitty after editing `kitty.conf`) before any paint can happen, so do that step
before testing.

## Install

Pick one of the two methods, then run `flick install` (see
[Configure Claude Code](#configure-claude-code)).

**Homebrew (macOS).** A Homebrew tap ships a prebuilt binary:

```sh
brew install evgfitil/tap/flick
```

**Linux installer.** A `curl | sh` script downloads the matching release
archive, verifies its SHA-256 checksum, and installs the binary to
`$HOME/.local/bin` (override with `PREFIX`):

```sh
curl -fsSL https://raw.githubusercontent.com/evgfitil/flick/main/install.sh | sh
```

The installer warns if the install dir is not on your `PATH`. Pin a specific
release with `VERSION` (e.g. `VERSION=v0.1.0`); the default is the latest release.

## Configure Claude Code

Register flick's hooks with one command:

```sh
flick install
```

This idempotently writes the four Claude Code hooks into
`~/.claude/settings.json`, using flick's **absolute** path so they fire
regardless of the hook environment's `PATH`. Existing flick hooks are updated in
place (re-running is safe), unrelated hooks and keys are preserved, and the prior
file is backed up to `settings.json.bak-<timestamp>` before any write. After
wiring the hooks, `flick install` prints the Kitty remote-control guidance (see
[Configure Kitty](#configure-kitty)).

Preview the change without touching anything:

```sh
flick install --dry-run     # prints the resulting settings.json, writes nothing
```

To remove the hooks again (emptied event arrays are pruned, foreign hooks stay):

```sh
flick uninstall             # --dry-run also supported
```

To confirm the hooks are firing, set `FLICK_DEBUG=1` where the hook process can
see it — export it before launching Claude Code, or add an `env` block to
`settings.json` — and watch the log (see
[Environment variables](#environment-variables)).

### Manual setup

If you prefer to edit `~/.claude/settings.json` yourself, add the hooks below.
Each hook pipes its event JSON into `flick hook`. The `Notification` hook uses
the `permission_prompt` matcher so only permission prompts paint the needs-you
color (matcher-only discrimination — `flick` does not rely on the free-text
message wording). Replace `flick` with an absolute path (e.g.
`"$HOME"/go/bin/flick`) if the hook environment's `PATH` does not include the
binary.

```json
{
  "hooks": {
    "UserPromptSubmit": [
      { "hooks": [{ "type": "command", "command": "flick hook" }] }
    ],
    "Notification": [
      {
        "matcher": "permission_prompt",
        "hooks": [{ "type": "command", "command": "flick hook" }]
      }
    ],
    "Stop": [
      { "hooks": [{ "type": "command", "command": "flick hook" }] }
    ],
    "SessionEnd": [
      { "hooks": [{ "type": "command", "command": "flick hook" }] }
    ]
  }
}
```

## Configure Kitty

`flick` needs Kitty remote control enabled over a socket. Add to `kitty.conf`:

```conf
# Allow remote control only over the listen socket, not the TTY escape channel.
allow_remote_control socket-only

# A user-scoped, per-instance socket. {kitty_pid} keeps each instance distinct
# and the path private to your user.
listen_on unix:/tmp/kitty-{kitty_pid}
```

Restart Kitty (or start a new instance) so the socket is created. `flick` reads
the resulting `KITTY_LISTEN_ON` from the environment the session inherits.

### Security

`allow_remote_control` is a trust boundary: any process that can reach the
listen socket can drive your terminal (read the screen, run `launch`, change
colors). Keep that exposure small:

- prefer `socket-only` over `yes`: it disables the in-band TTY control channel,
  so a hostile program that only writes to your terminal cannot issue remote
  commands;
- keep `listen_on` on a user-private path (e.g. `unix:/tmp/kitty-{kitty_pid}`,
  owned and readable only by you). Do not expose it over TCP;
- treat any process running in the tab — including hooks — as trusted, because
  it already inherits the socket.

For defense in depth, scope a password to just the command `flick` needs, so a
leaked socket grants only `set-tab-color` rather than full remote control. In
`kitty.conf`:

```conf
allow_remote_control password
remote_control_password "<your-token>" set-tab-color
```

Put the same token in `~/.config/kitty/rc-pass` (mode `0600`). `kitten @` reads
that file automatically, so `flick` needs no extra configuration. This costs a
Kitty restart and switches global remote control to password auth for every tool
that uses it; it is an opt-in hardening step, not the default.

## Configuration

Theme and appearance come from an optional YAML file, resolved from the first
that exists: `$FLICK_CONFIG` → `$XDG_CONFIG_HOME/flick/config.yaml` →
`~/.config/flick/config.yaml`. A missing file is fine — the defaults
(`signal`/`light`) are used.

Create the file with `flick init` instead of hand-editing it; it writes a
commented `config.yaml` to the first configured destination (same search order)
and bakes in any `--theme` / `--appearance` you pass:

```sh
flick init                              # write the default commented config
flick init --theme terra --appearance dark   # bake chosen values in
flick init --force                      # overwrite an existing file (backed up first)
flick init --dry-run                    # print the path and contents, write nothing
```

The rendered file:

```yaml
# ~/.config/flick/config.yaml
theme: signal       # signal | terra | glacier   (default: signal)
appearance: light   # light | dark               (default: light)
```

Resolution precedence (last wins): built-in default → config file →
`FLICK_THEME` / `FLICK_APPEARANCE` → `FLICK_COLOR_*`. A malformed file or unknown
value falls back to the default (logged only when diagnostics are on).

## Commands

```text
flick hook       read a hook event on stdin and paint the current tab
flick clear      reset the current tab color to the Kitty default
flick init       write a commented config.yaml to the config destination
flick install    register flick's hooks in ~/.claude/settings.json
flick uninstall  remove flick's hooks from ~/.claude/settings.json
flick version    print the flick version
```

`install` and `uninstall` accept an optional `--dry-run` flag that prints what
would change and writes nothing. `init` also accepts `--dry-run`, plus
`--theme` / `--appearance` to bake in values and `--force` to overwrite an
existing file (backed up to `config.yaml.bak-<timestamp>` first); without
`--force` an existing file is left untouched.

`flick clear` is your recovery hatch: if a tab is stuck on a color (for example
a session was killed before `SessionEnd` fired), run `flick clear` in that tab to
revert it to the Kitty default (the tab colors from your `kitty.conf`).

## Environment variables

| Variable                | Effect                                                  | Default           |
| ----------------------- | ------------------------------------------------------- | ----------------- |
| `FLICK_CONFIG`          | path to the YAML config file (overrides the default search) | search XDG, then HOME |
| `FLICK_THEME`           | select the theme (`signal`/`terra`/`glacier`); overrides the config file | `signal` |
| `FLICK_APPEARANCE`      | select the appearance (`light`/`dark`); overrides the config file | `light` |
| `FLICK_COLOR_WORKING`   | override the working state's tab background (accent preserved) | theme value |
| `FLICK_COLOR_NEEDS_YOU` | override the needs-you state's tab background (accent preserved) | theme value |
| `FLICK_COLOR_DONE`      | override the done state's tab background (accent preserved) | theme value |
| `FLICK_KITTEN`          | absolute path to the `kitten` binary                    | PATH, then known kitty.app paths |
| `FLICK_DEBUG`           | set to `1` to log to `$XDG_STATE_HOME/flick/flick.log`  | off               |
| `FLICK_LOG`             | log to this explicit file path (overrides `FLICK_DEBUG`)| off               |

Color overrides accept a hex value (`#rgb`, `#rrggbb`, or `#rrggbbaa`) or a
plain color name; an invalid value falls back to the theme color for that state.
A `FLICK_COLOR_*` override replaces only that state's active and inactive
backgrounds; the tab-title accent from the theme is preserved.

Diagnostics are off by default — `flick` writes nothing to disk unless
`FLICK_DEBUG` or `FLICK_LOG` is set. When `FLICK_DEBUG=1` and `XDG_STATE_HOME`
is unset, the log lands under `~/.local/state/flick/flick.log`.
