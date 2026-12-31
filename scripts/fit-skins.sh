#!/usr/bin/env bash
# Gives the desktop its skins:
#
#   ./scripts/fit-skins.sh          installs the packs in art/, the creatures and the hook below
#   ./scripts/fit-skins.sh --back   takes the skin off, then all of it away again
#
# It puts no skin on: `eggentic-theme skin cozy` does that. The packs go to
# ~/.local/share/eggentic/skins. The hook is one small file in the folder that
# Omarchy runs after each change of the theme. It tidies up when a person
# leaves a skin by picking another theme. The creatures are a plugin of
# Omarchy's shell, eggentic.creatures: they stand on the window in use while a
# skin is on, and do nothing without one. Nothing else is touched. It needs
# `eggentic-theme` on the PATH.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SHELF="${EGGENTIC_SKINS:-${XDG_DATA_HOME:-$HOME/.local/share}/eggentic/skins}"
# Omarchy looks for its hooks and plugins here, whatever XDG_CONFIG_HOME says.
HOOK="$HOME/.config/omarchy/hooks/theme-set.d/eggentic-skin"
CREW=eggentic.creatures
CREW_DST="$HOME/.config/omarchy/plugins/$CREW"
PACKS=(cozy showdown detective grill)

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

case "${1:-}" in
  "" | --back) ;;
  *) fail "I only know --back. Nothing was changed." ;;
esac

BIN="$(command -v eggentic-theme)" || fail "eggentic-theme is not on the PATH (cargo install --locked --path theme --root ~/.local). Nothing was changed."
[[ "$BIN" =~ ^/[A-Za-z0-9/._+-]+$ ]] || fail "the path of eggentic-theme has characters the hook can't hold: $BIN. Nothing was changed."
"$BIN" skin --help >/dev/null 2>&1 || fail "$BIN is from before the skins (cargo install --locked --path theme --root ~/.local). Nothing was changed."
command -v omarchy >/dev/null || fail "there is no command omarchy. Nothing was changed."

if [[ "${1:-}" == --back ]]; then
  "$BIN" skin off || fail "the skin didn't come off, so everything stays where it is."
  if [[ -d "$CREW_DST" ]]; then
    omarchy plugin disable "$CREW" || fail "the skin is off, but the creatures didn't switch off, so the rest stays where it is."
    rm -rf "$CREW_DST"
    omarchy-shell shell rescanPlugins >/dev/null || true
  fi
  rm -f "$HOOK"
  for pack in "${PACKS[@]}"; do rm -rf "${SHELF:?}/$pack"; done
  echo "FIT_SKINS_BACK_OK"
  exit 0
fi

for pack in "${PACKS[@]}"; do "$BIN" skin install "$ROOT/art/$pack" >/dev/null || fail "the pack $pack was not installed."; done
mkdir -p "$(dirname "$HOOK")"
cat >"$HOOK.new" <<EOF
#!/bin/bash
# Eggentic's: when you pick another theme, what is left of a skin goes away.
# ./scripts/fit-skins.sh writes this file, and --back takes it away.
[[ -x $BIN ]] && $BIN skin left "\$1" >/dev/null
exit 0
EOF
mv "$HOOK.new" "$HOOK"

# The creatures read the agents and the skin as the panel does, with the panel's
# own files. They get a copy, so that they also work without the panel.
NEW="$(mktemp -d)"
trap 'rm -rf "$NEW"' EXIT
cp "$ROOT/shell/plugins/$CREW/"* "$NEW/"
for shared in Model.js Skin.js SkinSource.qml PlainText.qml; do cp "$ROOT/shell/plugins/borderline.panel/$shared" "$NEW/"; done
omarchy plugin validate "$NEW" >/dev/null || fail "Omarchy doesn't take the creatures (reason above). The skins are installed."
crew_is() { omarchy plugin list --json | jq -e --arg id "$CREW" "any(.[]; .id == \$id and $1)" >/dev/null; }
# The marker .unfinished makes the next run do all of this again.
if ! diff -rq "$NEW" "$CREW_DST" >/dev/null 2>&1; then
  OLD="$([[ -d "$CREW_DST" ]] && echo yes || true)"
  rm -rf "$CREW_DST"
  mkdir -p "$CREW_DST"
  touch "$CREW_DST/.unfinished"
  cp "$NEW/"* "$CREW_DST/"
  omarchy-shell shell rescanPlugins >/dev/null || fail "the Omarchy shell doesn't answer, so the creatures are not switched on. Run this again."
  # A running shell can keep the code it loaded first.
  [[ -z "$OLD" ]] || omarchy restart shell || fail "the Omarchy shell didn't restart, so it may still show the old creatures. If the session is locked, unlock it, then run this again."
  # The shell looks for new folders on its own time.
  for _ in $(seq 1 40); do
    ! crew_is true || break
    sleep 0.25
  done
  crew_is true || fail "the Omarchy shell doesn't see the creatures yet. Run this again."
  rm -f "$CREW_DST/.unfinished"
fi
crew_is .enabled ||
  omarchy plugin enable "$CREW" || fail "the creatures didn't switch on. The skins are installed."
echo "FIT_SKINS_OK. Try: eggentic-theme skin cozy. Back with: eggentic-theme skin off"
