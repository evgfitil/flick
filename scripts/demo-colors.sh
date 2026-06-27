#!/usr/bin/env bash
# demo-colors.sh — set up a Kitty window for a static flick screenshot. Opens one
# OS window with four tabs colored as one flick theme's states — three Claude
# sessions (working, needs-you, done) and a focused "notes" tab showing a short
# static card about flick (with a color legend) — then exits. Run it once per
# theme/appearance to collect screenshots; a README GIF is assembled from those.
#
# Colors are the verified hex from docs/adr/0002-tab-themes.md, applied with the
# same `kitten @ set-tab-color` keys flick uses (active_fg/inactive_fg = accent,
# active_bg, inactive_bg).
#
# Usage:  scripts/demo-colors.sh [signal|terra|glacier] [dark|light]
# Run it on a matching dark/light Kitty theme, screenshot the window, then close
# it (Cmd+W). Collect all six (3 themes x 2 appearances) into docs/images/raw/ as
# <theme>-<appearance>.png.
set -euo pipefail

theme="${1:-signal}"
appearance="${2:-dark}"
case "$theme" in signal | terra | glacier) ;; *) echo "error: theme must be signal|terra|glacier (got '$theme')" >&2; exit 2 ;; esac
case "$appearance" in dark | light) ;; *) echo "error: appearance must be dark|light (got '$appearance')" >&2; exit 2 ;; esac

if [ -z "${KITTY_LISTEN_ON:-}" ]; then
  echo "error: KITTY_LISTEN_ON is unset — run this inside Kitty with remote control enabled" >&2
  exit 1
fi
kc() { kitten @ --to "$KITTY_LISTEN_ON" "$@"; }

# colors_for <state> -> "accent active_bg inactive_bg" for $theme/$appearance.
colors_for() {
  case "$theme/$appearance/$1" in
    signal/dark/working)   echo "#5fa3e6 #354454 #303a45" ;;
    signal/dark/needs)     echo "#ecb656 #514837 #413d34" ;;
    signal/dark/done)      echo "#b08fe6 #454054 #3a3845" ;;
    signal/light/working)  echo "#3f8fd6 #b9cbd8 #cbd4d8" ;;
    signal/light/needs)    echo "#e0a02e #ddcfb3 #dcd5c5" ;;
    signal/light/done)     echo "#9670d6 #cdc4d8 #d4d0d8" ;;
    terra/dark/working)    echo "#6bb8a4 #374846 #323d3d" ;;
    terra/dark/needs)      echo "#e89669 #50413b #413936" ;;
    terra/dark/done)       echo "#b88cb6 #463f4a #3b383f" ;;
    terra/light/working)   echo "#4f9d8a #bdcec7 #ccd5cf" ;;
    terra/light/needs)     echo "#d97b4f #dbc7ba #dcd1c9" ;;
    terra/light/done)      echo "#9d6b9b #cec3cb #d5d0d1" ;;
    glacier/dark/working)  echo "#52c4d4 #324a50 #2f3e43" ;;
    glacier/dark/needs)    echo "#e6c45a #504a38 #413e34" ;;
    glacier/dark/done)     echo "#8a8de6 #3d3f54 #363845" ;;
    glacier/light/working) echo "#3aa9b8 #b8d1d1 #cad6d4" ;;
    glacier/light/needs)   echo "#d4a83a #dad1b5 #dbd6c7" ;;
    glacier/light/done)    echo "#6f72d4 #c4c5d7 #d0d0d8" ;;
  esac
}

# dot <state> — a ● in that state's accent color (truecolor escape).
dot() {
  local acc h
  read -r acc _ _ <<<"$(colors_for "$1")"
  h="${acc#\#}"
  printf '\033[38;2;%d;%d;%dm●\033[0m' "$((16#${h:0:2}))" "$((16#${h:2:2}))" "$((16#${h:4:2}))"
}

# set_tab <window-id> <title> <state>
set_tab() {
  local wid="$1" title="$2" acc abg ibg
  read -r acc abg ibg <<<"$(colors_for "$3")"
  kc set-tab-title --match "id:$wid" "$title"
  kc set-tab-color --match "id:$wid" \
    "active_fg=$acc" "inactive_fg=$acc" "active_bg=$abg" "inactive_bg=$ibg"
}

# Build the static "notes" card: a short blurb, the theme label, and the legend.
card_file="/tmp/flick-demo-card.txt"
{
  printf '\n  \033[1mflick\033[0m — Kitty tab status for Claude Code\n\n'
  printf '  Colors the current tab by session state, so you spot the\n'
  printf '  Claude session that needs you from another tab — see above:\n\n'
  printf '    %s  working      %s  needs you      %s  done\n\n' "$(dot working)" "$(dot needs)" "$(dot "done")"
  printf '  theme: %s · %s\n' "$theme" "$appearance"
  printf '  brew install evgfitil/tap/flick && flick install\n'
} > "$card_file"

blank='clear; printf "\033[?25l"; while :; do sleep 3600; done'
notes='clear; printf "\033[?25l"; cat /tmp/flick-demo-card.txt; while :; do sleep 3600; done'

api_w="$(kc launch --type=os-window --title=claude --cwd="$PWD" sh -c "$blank")"
kc focus-window --match "id:$api_w"
auth_w="$(kc launch --type=tab --title=claude --cwd="$PWD" sh -c "$blank")"
tests_w="$(kc launch --type=tab --title=claude --cwd="$PWD" sh -c "$blank")"
notes_w="$(kc launch --type=tab --title=notes --cwd="$PWD" sh -c "$notes")"

set_tab "$api_w" "claude · working" working
set_tab "$auth_w" "claude · needs you" needs
set_tab "$tests_w" "claude · done" "done"
kc set-tab-title --match "id:$notes_w" "notes · you"
kc set-tab-color --match "id:$notes_w" \
  active_fg=NONE inactive_fg=NONE active_bg=NONE inactive_bg=NONE
kc focus-window --match "id:$notes_w"   # you're in notes; the claude tabs are inactive

printf 'Static demo window open (%s/%s): [claude·working] [claude·needs-you] [claude·done] [notes].\n' "$theme" "$appearance"
printf 'Screenshot it as docs/images/raw/%s-%s.png, then close the window (Cmd+W).\n' "$theme" "$appearance"
