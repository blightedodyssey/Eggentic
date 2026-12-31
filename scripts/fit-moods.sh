#!/usr/bin/env bash
# Gives moods their key:
#
#   ./scripts/fit-moods.sh          Super+Ctrl+M brings back the last mood
#   ./scripts/fit-moods.sh --back   takes the key away again
#
# The key lives in one file of its own (shell/hypr/eggentic-moods.lua), in the
# folder that Omarchy loads after the person's settings, so none of those are
# edited. It needs `eggentic-theme` on the PATH (cargo install --path theme).
# If Hyprland doesn't take the file, it is taken away again.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
STATE_HOME="${XDG_STATE_HOME:-$HOME/.local/state}"
TOGGLES="$STATE_HOME/omarchy/toggles/hypr"
FILE="$TOGGLES/eggentic-moods.lua"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# Loads Hyprland's settings again and prints what is wrong with them.
reload() { hyprctl --batch "reload ; configerrors" | sed -E '/^(ok)?[[:space:]]*$/d'; }

# What Super+Ctrl+M does now, if anything. Super is 64 and Ctrl 4; M is key 58.
on_the_key() {
  hyprctl binds -j | jq -r '.[]
    | select(.modmask == 68 and (.submap // "") == "")
    | select((.key | ascii_upcase) == "M" or .keycode == 58)
    | (.description // .arg // "")'
}

case "${1:-}" in
  "") ;;
  --back)
    [[ -f "$FILE" ]] || fail "$FILE is not there, so there is nothing to take away. Nothing was changed."
    rm -f "$FILE" "$FILE.new"
    reload >/dev/null || true
    echo "FIT_MOODS_BACK_OK"
    exit 0
    ;;
  *) fail "I only know --back. Nothing was changed." ;;
esac

[[ ! -e "$FILE" ]] || fail "$FILE is already there. Take it away with --back first. Nothing was changed."
hyprctl -j version >/dev/null || fail "Hyprland doesn't answer. Nothing was changed."
grep -Eqs '^[[:space:]]*require\("default\.hypr\.toggles"\)' "$CONFIG_HOME/hypr/hyprland.lua" ||
  fail "$CONFIG_HOME/hypr/hyprland.lua doesn't load Omarchy's folder for such files (default.hypr.toggles). Nothing was changed."
BIN="$(command -v eggentic-theme)" || fail "eggentic-theme is not on the PATH (cargo install --path theme). Nothing was changed."
[[ "$BIN" =~ ^[A-Za-z0-9/._+-]+$ ]] || fail "the path of eggentic-theme has characters this file can't hold: $BIN. Nothing was changed."
OLD_ERRORS="$(reload)"
[[ -z "$OLD_ERRORS" ]] || fail "Hyprland already has errors in its settings: $OLD_ERRORS. Nothing was changed."
TAKEN="$(on_the_key)"
[[ -z "$TAKEN" ]] || fail "Super+Ctrl+M is taken ($TAKEN). Nothing was changed."

mkdir -p "$TOGGLES"
sed -e "s#@BIN@#$BIN#g" "$ROOT/shell/hypr/eggentic-moods.lua" >"$FILE.new"
mv "$FILE.new" "$FILE"
NEW_ERRORS="$(reload)"
if [[ -n "$NEW_ERRORS" || "$(on_the_key)" != *Eggentic* ]]; then
  rm -f "$FILE"
  reload >/dev/null || true
  fail "Hyprland didn't take the key (${NEW_ERRORS:-no Super+Ctrl+M after the reload}). It was taken away again."
fi

echo "FIT_MOODS_OK. Super+Ctrl+M brings back the last mood. Back with: ./scripts/fit-moods.sh --back"
