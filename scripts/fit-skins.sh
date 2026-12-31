#!/usr/bin/env bash
# Gives the desktop its skins:
#
#   ./scripts/fit-skins.sh          installs the packs in art/ and the hook below
#   ./scripts/fit-skins.sh --back   takes the skin off, then both away again
#
# It puts no skin on: `eggentic-theme skin cozy` does that. The packs go to
# ~/.local/share/eggentic/skins. The hook is one small file in the folder that
# Omarchy runs after each change of the theme. It tidies up when a person
# leaves a skin by picking another theme. Nothing else is touched. It needs
# `eggentic-theme` on the PATH.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SHELF="${EGGENTIC_SKINS:-${XDG_DATA_HOME:-$HOME/.local/share}/eggentic/skins}"
# Omarchy looks for its hooks here, whatever XDG_CONFIG_HOME says.
HOOK="$HOME/.config/omarchy/hooks/theme-set.d/eggentic-skin"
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

if [[ "${1:-}" == --back ]]; then
  "$BIN" skin off || fail "the skin didn't come off, so everything stays where it is."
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
echo "FIT_SKINS_OK. Try: eggentic-theme skin cozy. Back with: eggentic-theme skin off"
