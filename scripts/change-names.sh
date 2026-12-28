#!/usr/bin/env bash
# Aether is Omarchy's theme app, so the panel that was installed as
# "eggentic-aether" gets the name Border-line everywhere:
#
#   ./scripts/change-names.sh          gives an installed panel its new names
#   ./scripts/change-names.sh --back   gives it the old names again
#
# The old files are kept until somebody deletes them, and if a step fails the
# old names come back by themselves. The bar is changed with Omarchy's own
# commands, so no config file is edited here.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
STATE_HOME="${XDG_STATE_HOME:-$HOME/.local/state}"
BIN_DIR="$HOME/.local/bin"
UNIT_DIR="$CONFIG_HOME/systemd/user"
PLUGIN_DIR="$CONFIG_HOME/omarchy/plugins"

OLD_NAME="eggentic-aether"
OLD_ID="eggentic.aether"
NEW_NAME="borderline-panel"
NEW_ID="borderline.panel"

STATE_DIR="$STATE_HOME/$NEW_NAME"
KEEP="$STATE_DIR/old-names"
OLD_UNDO="$STATE_HOME/aether/last-undo.json"
NEW_UNDO="$STATE_DIR/last-undo.json"
TOGGLES="$STATE_HOME/omarchy/toggles/hypr"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

on_bar() { [[ "$(omarchy-shell shell listShellConfig 2>/dev/null)" == *"\"$1\""* ]]; }

# A theme that brings a bar of its own needs to have neither of them.
on_own_bar() {
  local there=0
  omarchy-shell -q shell setThemeAside true >/dev/null 2>&1 || true
  on_bar "$1" || there=1
  omarchy-shell -q shell setThemeAside false >/dev/null 2>&1 || true
  return "$there"
}

# Puts one widget in the place of the other. The shell only knows a new folder
# after it has looked again, and it answers before it has looked. A theme can
# bring a bar of its own, so the person's own bar has its turn first.
swap_widget() {
  local from="$1" to="$2" aside focus
  omarchy-shell shell rescanPlugins >/dev/null || return
  for _ in $(seq 1 50); do
    [[ "$(omarchy-shell shell listPlugins)" != *"\"$to\""* ]] || break
    sleep 0.1
  done
  for aside in true false; do
    omarchy-shell -q shell setThemeAside "$aside" >/dev/null 2>&1 || true
    on_bar "$from" || continue
    focus="$(omarchy bar get "$from" focusEnabled 2>/dev/null)" || focus=""
    omarchy bar put "$to" --before "$from" || return
    on_bar "$to" || return
    if [[ -n "$focus" ]]; then
      omarchy bar set "$to" focusEnabled "$focus" --json || return
    fi
    omarchy plugin disable "$from" || return
  done
}

# Nothing stops this halfway, and no step that fails keeps the next one from its
# turn. What counts is how it looks at the end. It can run again at any time.
put_back() {
  trap '' INT TERM HUP PIPE
  set +e
  echo "Going back to the old names. This takes some seconds." >&2 || exec >/dev/null 2>&1 # The terminal can be gone.
  systemctl --user disable --now "$NEW_NAME.service" >/dev/null 2>&1
  [[ ! -d "$KEEP/$OLD_ID" || -e "$PLUGIN_DIR/$OLD_ID" ]] || mv "$KEEP/$OLD_ID" "$PLUGIN_DIR/$OLD_ID"
  [[ ! -f "$KEEP/$OLD_NAME" ]] || mv "$KEEP/$OLD_NAME" "$BIN_DIR/$OLD_NAME"
  [[ ! -f "$KEEP/$OLD_NAME.service" ]] || mv "$KEEP/$OLD_NAME.service" "$UNIT_DIR/$OLD_NAME.service"
  if [[ -f "$NEW_UNDO" ]]; then
    mkdir -p "$(dirname "$OLD_UNDO")"
    mv "$NEW_UNDO" "$OLD_UNDO"
  fi
  rm -f "${UNIT_DIR:?}/$NEW_NAME.service" "${BIN_DIR:?}/$NEW_NAME"
  systemctl --user daemon-reload
  systemctl --user reset-failed "$OLD_NAME.service" 2>/dev/null
  systemctl --user enable "$OLD_NAME.service"
  systemctl --user restart "$OLD_NAME.service"

  omarchy restart shell
  swap_widget "$NEW_ID" "$OLD_ID"
  if ! on_own_bar "$OLD_ID" || on_own_bar "$NEW_ID" || on_bar "$NEW_ID"; then
    fail "the files and the service have their old names again, but the bar does not show $OLD_ID. Bring the bar back (omarchy restart shell), then run this again with --back."
  fi
  if [[ -d "$PLUGIN_DIR/$NEW_ID" ]]; then
    rm -r "${PLUGIN_DIR:?}/${NEW_ID:?}"
    omarchy-shell shell rescanPlugins >/dev/null
  fi
  rmdir "$KEEP" "$STATE_DIR" 2>/dev/null

  local old
  for old in "$BIN_DIR/$OLD_NAME" "$UNIT_DIR/$OLD_NAME.service" "$PLUGIN_DIR/$OLD_ID/manifest.json"; do
    [[ -f "$old" ]] || fail "$old is missing"
  done
  sleep 3 # A service that can't start still looks active for a moment.
  systemctl --user is-active --quiet "$OLD_NAME.service" ||
    fail "$OLD_NAME.service is not running. Its log says why: journalctl --user -u $OLD_NAME.service"
  set -e
}

case "${1:-}" in
  "") ;;
  --back)
    # A run that was cut short can have left some of them where they were.
    [[ (-f "$KEEP/$OLD_NAME" || -f "$BIN_DIR/$OLD_NAME") &&
      (-f "$KEEP/$OLD_NAME.service" || -f "$UNIT_DIR/$OLD_NAME.service") &&
      (-d "$KEEP/$OLD_ID" || -d "$PLUGIN_DIR/$OLD_ID") ]] ||
      fail "the files with the old names are not in $KEEP. Nothing was changed."
    ! grep -RIqsF "$NEW_ID" "$TOGGLES" ||
      fail "Super+Y still opens the panel by its new name. Run ./scripts/fit-desktop.sh --back first. Nothing was changed."
    put_back
    echo "OLD_NAMES_OK"
    exit 0
    ;;
  *) fail "I only know --back. Nothing was changed." ;;
esac

# Everything that can be known beforehand is checked before anything changes.
for new in "$BIN_DIR/$NEW_NAME" "$UNIT_DIR/$NEW_NAME.service" "$PLUGIN_DIR/$NEW_ID" "$KEEP"; do
  [[ ! -e "$new" ]] || fail "$new is already there, so this has run before. If it was cut short, run it with --back first. Nothing was changed."
done
[[ -f "$BIN_DIR/$OLD_NAME" && -f "$UNIT_DIR/$OLD_NAME.service" && -d "$PLUGIN_DIR/$OLD_ID" ]] ||
  fail "the panel is not installed under its old names. Nothing was changed."

# A shortcut or a service of somebody else would lose what it starts.
OTHERS="$(grep -RIlE "$OLD_NAME|${OLD_ID/./\\.}" \
  "$CONFIG_HOME/hypr" "$TOGGLES" "$CONFIG_HOME/autostart" "$UNIT_DIR" 2>/dev/null |
  grep -vE "/$OLD_NAME\.service$" || true)"
[[ -z "$OTHERS" ]] || fail "these files use the old name, so they would stop working: $OTHERS. Nothing was changed."

[[ ! -e "$UNIT_DIR/$OLD_NAME.service.d" ]] || fail "$UNIT_DIR/$OLD_NAME.service.d has changes to the service that would get lost. Nothing was changed."

omarchy-shell shell ping >/dev/null || fail "the Omarchy shell doesn't answer. Nothing was changed."
omarchy plugin validate "$ROOT/shell/plugins/$NEW_ID"
go -C "$ROOT" build -o /dev/null ./cmd/borderline-panel

undo_all() {
  local code=$?
  trap - EXIT
  if ((code != 0)); then
    put_back
    echo "OLD_NAMES_OK, but the change of the names failed (reason above)." >&2 || true
  fi
  exit "$code"
}
trap undo_all EXIT
trap 'exit 130' INT TERM HUP

mkdir -p -m 700 "$STATE_DIR"
mkdir -m 700 "$KEEP"
cp -a "$ROOT/shell/plugins/$NEW_ID" "$PLUGIN_DIR/$NEW_ID"
swap_widget "$OLD_ID" "$NEW_ID"

systemctl --user disable --now "$OLD_NAME.service"
mv "$UNIT_DIR/$OLD_NAME.service" "$BIN_DIR/$OLD_NAME" "$PLUGIN_DIR/$OLD_ID" "$KEEP/"
# The folder "aether" may belong to the theme app too, so only our file moves.
if [[ -f "$OLD_UNDO" ]]; then
  mv "$OLD_UNDO" "$NEW_UNDO"
  rmdir "$(dirname "$OLD_UNDO")" 2>/dev/null || true
fi

"$ROOT/scripts/deploy-local.sh"

echo "NEW_NAMES_OK. The old files are in $KEEP. Back with: ./scripts/change-names.sh --back"
