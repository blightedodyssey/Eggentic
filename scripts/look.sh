#!/usr/bin/env bash
# Gives the desktop Eggentic's look, with Omarchy's own settings:
#
#   ./scripts/look.sh          square corners on windows, the bar, menus, panels
#                              and notifications, and one coding font for all
#                              of the shell's text
#   ./scripts/look.sh --back   the corners and the font as they were before
#
# The colours stay the theme's. Nothing here runs in the background: the font
# follows `omarchy font set` by a hook that runs only then.
#
# The corners: Omarchy's shell draws its corners as round as Hyprland draws the
# windows', so one setting does all of them. That setting is Omarchy's own
# `omarchy hyprland corners`, or, where an Omarchy doesn't have that command,
# a file of ours in the folder that Omarchy loads after the person's settings.
#
# The font: Omarchy's shell writes most of its text in the coding font that
# `omarchy font set` chose, but the text of notifications in a plain font. One
# line in ~/.config/omarchy/shell.toml, the file where Omarchy keeps the text
# size, puts that in the coding font too. A hook keeps that line on the font
# that `omarchy font set` picks later.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONFIG_HOME="$HOME/.config"
STATE_HOME="${XDG_STATE_HOME:-$HOME/.local/state}"
TOGGLES="$STATE_HOME/omarchy/toggles/hypr"
CORNERS_FILE="$TOGGLES/eggentic-corners.lua"
SHELL_TOML="$CONFIG_HOME/omarchy/shell.toml"
HOOK="$CONFIG_HOME/omarchy/hooks/font-set.d/eggentic-one-font"
STATE="$STATE_HOME/eggentic/look.state"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# The family under [font] in the person's shell.toml, or nothing.
current_family() {
  [[ -f "$SHELL_TOML" ]] || return 0
  awk '
    /^[[:space:]]*\[/ { in_font = ($0 ~ /^[[:space:]]*\[font\]([[:space:]]|#|$)/); next }
    in_font && /^[[:space:]]*family[[:space:]]*=/ {
      v = $0
      sub(/^[^=]*=[[:space:]]*["\047]/, "", v)
      sub(/["\047].*$/, "", v)
      print v
      exit
    }
  ' "$SHELL_TOML"
}

has_corners_command() { command -v omarchy-hyprland-corners >/dev/null 2>&1; }

# What the state file says, by key.
state() { sed -n "s/^$1=//p" "$STATE" 2>/dev/null | head -n 1; }

put_back() {
  trap '' INT TERM HUP PIPE
  set +e
  local bad="" corners family
  corners="$(state corners)"
  family="$(state family)"
  if [[ "$corners" == "ours" ]]; then
    rm -f "$CORNERS_FILE"
    hyprctl reload >/dev/null 2>&1
    [[ ! -e "$CORNERS_FILE" ]] || bad="the square corners are still there"
  elif [[ -n "$corners" && "$corners" != "sharp" ]]; then
    # Only while they are still the square ones from here: corners that the
    # person chose since stay as they are.
    if [[ "$(omarchy-hyprland-corners 2>/dev/null)" == "sharp" ]]; then
      omarchy-hyprland-corners "$corners" >/dev/null 2>&1 || bad="the corners didn't go back to $corners"
    fi
  fi
  if [[ -f "$STATE" ]] && grep -q '^family=' "$STATE"; then
    bash "$ROOT/shell/omarchy/eggentic-one-font.sh" "$family" || bad="the font in $SHELL_TOML didn't go back"
    # A file that was made here and holds nothing else any more goes too.
    if [[ "$(state toml)" == "made" && -f "$SHELL_TOML" ]] && ! grep -Eqv '^[[:space:]]*(\[font\])?[[:space:]]*$' "$SHELL_TOML"; then
      rm -f "$SHELL_TOML"
    fi
  fi
  rm -f "$HOOK"
  [[ -n "$bad" ]] || rm -f "$STATE"
  set -e
  [[ -z "$bad" ]] || fail "$bad"
}

case "${1:-}" in
  "") ;;
  --back)
    [[ -f "$STATE" ]] || fail "$STATE is not there, so there is nothing to put back. Nothing was changed."
    put_back
    echo "LOOK_BACK_OK"
    exit 0
    ;;
  *) fail "I only know --back. Nothing was changed." ;;
esac

# Everything that can be known beforehand is checked before anything changes.
[[ ! -e "$STATE" ]] || fail "the look is already on ($STATE). Take it away with --back first. Nothing was changed."
[[ ! -e "$HOOK" ]] || fail "$HOOK is already there. Nothing was changed."
[[ ! -e "$CORNERS_FILE" ]] || fail "$CORNERS_FILE is already there. Nothing was changed."
hyprctl -j version >/dev/null 2>&1 || fail "Hyprland doesn't answer. Nothing was changed."
FONT="$(fc-match -f '%{family[0]}' monospace 2>/dev/null || true)"
[[ -n "$FONT" ]] || fail "fc-match doesn't name a coding font for monospace. Nothing was changed."
[[ "$FONT" =~ ^[[:alnum:]][[:alnum:]\ ._+-]*$ ]] || fail "the coding font is called '$FONT', which Omarchy's shell can't read from shell.toml. Nothing was changed."
if has_corners_command; then
  CORNERS="$(omarchy-hyprland-corners)"
  [[ "$CORNERS" =~ ^(theme|sharp|rounded)$ ]] || fail "omarchy hyprland corners says '$CORNERS', which I don't know. Nothing was changed."
else
  CORNERS="ours"
fi
FAMILY="$(current_family)"

undo_all() {
  local code=$?
  trap - EXIT
  if ((code != 0)); then
    put_back
    echo "LOOK_BACK_OK, but it did not work out (reason above). Everything is as before." >&2 || true
  fi
  exit "$code"
}

trap undo_all EXIT
trap 'exit 130' INT TERM HUP
mkdir -p "$(dirname "$STATE")"
# Written first, so that a step that fails halfway can be put back.
TOML="kept"
[[ -e "$SHELL_TOML" ]] || TOML="made"
printf 'corners=%s\nfamily=%s\ntoml=%s\n' "$CORNERS" "$FAMILY" "$TOML" >"$STATE"

if [[ "$CORNERS" == "ours" ]]; then
  mkdir -p "$TOGGLES"
  cp "$ROOT/shell/hypr/eggentic-corners.lua" "$CORNERS_FILE.new"
  mv "$CORNERS_FILE.new" "$CORNERS_FILE"
  hyprctl reload >/dev/null
elif [[ "$CORNERS" != "sharp" ]]; then
  omarchy-hyprland-corners sharp >/dev/null
  [[ "$(omarchy-hyprland-corners)" == "sharp" ]] || fail "omarchy hyprland corners didn't take sharp"
fi

mkdir -p "$(dirname "$HOOK")"
cp "$ROOT/shell/omarchy/eggentic-one-font.sh" "$HOOK"
bash "$HOOK" "$FONT"
[[ "$(current_family)" == "$FONT" ]] || fail "the font didn't get into $SHELL_TOML"

echo "LOOK_OK: square corners, all of the shell in $FONT. Back with: ./scripts/look.sh --back"
