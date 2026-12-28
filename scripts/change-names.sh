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

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# Puts one widget in the place of the other. The shell only knows a new folder
# after it has looked again, and it answers before it has looked.
swap_widget() {
  local from="$1" to="$2"
  omarchy-shell shell rescanPlugins >/dev/null
  for _ in $(seq 1 50); do
    omarchy-shell shell listPlugins | grep -qF "\"$to\"" && break
    sleep 0.1
  done
  omarchy bar put "$to" --before "$from"
  omarchy plugin disable "$from"
}

put_back() {
  local old
  systemctl --user disable --now "$NEW_NAME.service" >/dev/null 2>&1 || true
  if [[ -d "$KEEP/$OLD_ID" && ! -e "$PLUGIN_DIR/$OLD_ID" ]]; then
    mv "$KEEP/$OLD_ID" "$PLUGIN_DIR/$OLD_ID"
  fi
  if [[ -f "$KEEP/$OLD_NAME" ]]; then
    mv "$KEEP/$OLD_NAME" "$BIN_DIR/$OLD_NAME"
  fi
  if [[ -f "$KEEP/$OLD_NAME.service" ]]; then
    mv "$KEEP/$OLD_NAME.service" "$UNIT_DIR/$OLD_NAME.service"
  fi
  if [[ -f "$NEW_UNDO" ]]; then
    mkdir -p "$(dirname "$OLD_UNDO")"
    mv "$NEW_UNDO" "$OLD_UNDO"
  fi

  swap_widget "$NEW_ID" "$OLD_ID" || true
  if [[ -d "$PLUGIN_DIR/$NEW_ID" ]]; then
    rm -r "${PLUGIN_DIR:?}/${NEW_ID:?}"
  fi
  rm -f "${UNIT_DIR:?}/$NEW_NAME.service" "${BIN_DIR:?}/$NEW_NAME"
  rmdir "$KEEP" "$STATE_DIR" 2>/dev/null || true

  systemctl --user daemon-reload
  systemctl --user enable --now "$OLD_NAME.service"
  systemctl --user restart "$OLD_NAME.service"
  omarchy restart shell || true

  for old in "$BIN_DIR/$OLD_NAME" "$UNIT_DIR/$OLD_NAME.service" "$PLUGIN_DIR/$OLD_ID/manifest.json"; do
    [[ -f "$old" ]] || fail "$old is missing"
  done
  systemctl --user is-active --quiet "$OLD_NAME.service" ||
    fail "$OLD_NAME.service is not running. Its log says why: journalctl --user -u $OLD_NAME.service"
}

case "${1:-}" in
  "") ;;
  --back)
    [[ -f "$KEEP/$OLD_NAME" && -f "$KEEP/$OLD_NAME.service" && -d "$KEEP/$OLD_ID" ]] ||
      fail "the files with the old names are not in $KEEP. Nothing was changed."
    put_back
    echo "OLD_NAMES_OK"
    exit 0
    ;;
  *) fail "I only know --back. Nothing was changed." ;;
esac

# Everything that can be known beforehand is checked before anything changes.
[[ -f "$BIN_DIR/$OLD_NAME" && -f "$UNIT_DIR/$OLD_NAME.service" && -d "$PLUGIN_DIR/$OLD_ID" ]] ||
  fail "the panel is not installed under its old names. Nothing was changed."
for new in "$BIN_DIR/$NEW_NAME" "$UNIT_DIR/$NEW_NAME.service" "$PLUGIN_DIR/$NEW_ID" "$KEEP"; do
  [[ ! -e "$new" ]] || fail "$new is already there. Nothing was changed."
done

# A shortcut or a service of somebody else would lose what it starts.
OTHERS="$(grep -rIlE "$OLD_NAME|${OLD_ID/./\\.}" \
  "$CONFIG_HOME/hypr" "$CONFIG_HOME/autostart" "$UNIT_DIR" 2>/dev/null |
  grep -vE "/$OLD_NAME\.service$" || true)"
[[ -z "$OTHERS" ]] || fail "these files use the old name, so they would stop working: $OTHERS. Nothing was changed."

omarchy-shell shell ping >/dev/null || fail "the Omarchy shell doesn't answer. Nothing was changed."
omarchy plugin validate "$ROOT/shell/plugins/$NEW_ID"
go -C "$ROOT" build -o /dev/null ./cmd/borderline-panel

undo_all() {
  local code=$?
  trap - EXIT
  if ((code != 0)); then
    echo "A step failed (reason above). The old names come back now." >&2
    put_back
    echo "OLD_NAMES_OK, but the change of the names failed." >&2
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
