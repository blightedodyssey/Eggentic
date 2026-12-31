#!/usr/bin/env bash
# Gives Border-line its place on the desktop:
#
#   ./scripts/fit-desktop.sh          Super+B opens the app, Super+Y its panel in
#                                     the bar, Super+E the mode wheel, the app
#                                     has workspace 6 for itself
#                                     and is there after the login, and the bar
#                                     shows the workspace numbers
#   ./scripts/fit-desktop.sh --back   takes all of that away again
#
# Everything for Hyprland is in one file of its own, in the folder that Omarchy
# loads after the person's settings, so none of those are edited. If a step
# fails, it goes back by itself.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
STATE_HOME="${XDG_STATE_HOME:-$HOME/.local/state}"
TOGGLES="$STATE_HOME/omarchy/toggles/hypr"
FILE="$TOGGLES/borderline.lua"
WORKSPACE=6
NUMBERS="omarchy.workspaces"
THEME_DIR="$STATE_HOME/omarchy/current"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

on_bar() { [[ "$(omarchy-shell shell listShellConfig 2>/dev/null)" == *"\"$1\""* ]]; }

# A theme can bring a bar of its own, so there are two bars to look at: the
# person's, with the theme set aside, and the one that shows now.
each_bar() {
  local aside
  for aside in true false; do
    omarchy-shell -q shell setThemeAside "$aside" >/dev/null 2>&1 || true
    "$@" "$aside" || {
      omarchy-shell -q shell setThemeAside false >/dev/null 2>&1 || true
      return 1
    }
  done
}

# The name of the theme, when it brings a bar of its own.
theme_with_bar() {
  [[ ! -f "$THEME_DIR/theme/unpacked/shell.json" ]] || tr -cd '[:alnum:]._ -' <"$THEME_DIR/theme.name"
}

without_numbers() { on_bar "$NUMBERS" || printf '%s ' "$1"; }

put_numbers() {
  [[ " $MISSING" == *" $1 "* ]] || return 0
  on_bar "$NUMBERS" || omarchy bar put "$NUMBERS" --after omarchy.menu >/dev/null || return
  on_bar "$NUMBERS"
}

take_numbers() {
  [[ " $MISSING" == *" $1 "* ]] || return 0
  ! on_bar "$NUMBERS" || omarchy plugin disable "$NUMBERS" || return
  ! on_bar "$NUMBERS"
}

# The shortcuts on Super and one of the three keys, as "key: what it does". A
# shortcut can also go by the place of the key: 56 is B, 29 is Y, 26 is E.
shortcuts() {
  hyprctl binds -j | jq -r '.[]
    | select(.modmask == 64 and (.submap // "") == "")
    | ({"56": "B", "29": "Y", "26": "E"}[.keycode | tostring] // (.key | ascii_upcase)) as $key
    | select($key | IN("B", "Y", "E"))
    | "Super+\($key): \(.description // .arg // "")"'
}

# Loads Hyprland's settings again and prints what is wrong with them. Asked for
# later, the errors can be gone: Hyprland forgets them with the next command.
reload() { hyprctl --batch "reload ; configerrors" | sed -E '/^(ok)?[[:space:]]*$/d'; }

put_back() {
  trap '' INT TERM HUP PIPE
  set +e
  local bad="" theme
  MISSING="$(sed -n 's/^-- numbers put on the bar: //p' "$FILE" 2>/dev/null)"
  theme="$(sed -n 's/^-- and on the bar of the theme: //p' "$FILE" 2>/dev/null)"
  if [[ "$theme" != "$(theme_with_bar)" ]]; then
    # Another theme's bar is none of our business.
    [[ "$MISSING" != *false* || -z "$theme" ]] ||
      echo "The bar of the theme $theme keeps its workspace numbers. To lose them there too, switch to it and run: omarchy plugin disable $NUMBERS" >&2 || true
    MISSING="${MISSING/false/}"
  fi
  each_bar take_numbers || bad="the workspace numbers are still on the bar"
  rm -f "$FILE" "$FILE.new"
  reload >/dev/null
  [[ -z "$(shortcuts | grep -E "Border-line|Eggentic")" ]] || bad="the shortcuts are still there"
  [[ -z "$bad" ]] || fail "$bad"
  set -e
}

case "${1:-}" in
  "") ;;
  --back)
    [[ -f "$FILE" ]] || fail "$FILE is not there, so there is nothing to take away. Nothing was changed."
    hyprctl -j version >/dev/null || fail "Hyprland doesn't answer. Nothing was changed."
    put_back
    echo "FIT_DESKTOP_BACK_OK"
    exit 0
    ;;
  *) fail "I only know --back. Nothing was changed." ;;
esac

# Everything that can be known beforehand is checked before anything changes.
[[ ! -e "$FILE" ]] || fail "$FILE is already there. Take it away with --back first. Nothing was changed."
hyprctl -j version >/dev/null || fail "Hyprland doesn't answer. Nothing was changed."
omarchy-shell shell ping >/dev/null || fail "the Omarchy shell doesn't answer. Nothing was changed."
grep -Eqs '^[[:space:]]*require\("default\.hypr\.toggles"\)' "$CONFIG_HOME/hypr/hyprland.lua" ||
  fail "$CONFIG_HOME/hypr/hyprland.lua doesn't load Omarchy's folder for such files (default.hypr.toggles). Nothing was changed."
command -v borderline >/dev/null || fail "the app is not installed: there is no command borderline. Nothing was changed."
PANEL=borderline.panel
on_bar "$PANEL" || fail "the panel is not on the bar. Install it first (./scripts/deploy-local.sh). Nothing was changed."
omarchy plugin list --json | jq -e '.[] | select(.id == "eggentic.modes") | .enabled' >/dev/null ||
  fail "the mode wheel is not switched on, so Super+E would do nothing. Install it first (./scripts/deploy-local.sh). Nothing was changed."
OLD_ERRORS="$(reload)"
[[ -z "$OLD_ERRORS" ]] || fail "Hyprland already has errors in its settings: $OLD_ERRORS. Nothing was changed."
TAKEN="$(shortcuts)"
[[ -z "$TAKEN" ]] || fail "a shortcut is taken ($TAKEN). Nothing was changed."
GUESTS="$(hyprctl clients -j | jq -r --arg w "$WORKSPACE" '[.[] | select(.workspace.name == $w and .class != "org.omarchy.borderline") | .class] | join(", ")')"
[[ -z "$GUESTS" ]] || fail "workspace $WORKSPACE is in use ($GUESTS). Move those windows away, then run this again. Nothing was changed."

undo_all() {
  local code=$?
  trap - EXIT
  if ((code != 0)); then
    put_back
    echo "FIT_DESKTOP_BACK_OK, but it did not work out (reason above). Everything is as before." >&2 || true
  fi
  exit "$code"
}

trap undo_all EXIT
trap 'exit 130' INT TERM HUP
MISSING="$(each_bar without_numbers)"
THEME="$(theme_with_bar)"
[[ -n "$THEME" ]] || MISSING="${MISSING/false/}" # Then there is only one bar.
mkdir -p "$TOGGLES"

sed -e "s/@PANEL@/$PANEL/g; s/@WORKSPACE@/$WORKSPACE/g; s/@NUMBERS@/$MISSING/; s/@THEME@/$THEME/" "$ROOT/shell/hypr/borderline.lua" >"$FILE.new"
mv "$FILE.new" "$FILE"
NEW_ERRORS="$(reload)"
[[ -z "$NEW_ERRORS" ]] || fail "Hyprland doesn't take the new file: $NEW_ERRORS"
[[ "$(shortcuts | grep -cE "Border-line|Eggentic")" == 3 ]] || fail "the shortcuts didn't come up: $(shortcuts)"
each_bar put_numbers || fail "the workspace numbers didn't get onto the bar"

echo "FIT_DESKTOP_OK. Back with: ./scripts/fit-desktop.sh --back"
