#!/usr/bin/env bash
# Puts the cozy room and its creatures on this computer, over a panel that is
# installed already, and takes them away again:
#
#   ./scripts/try-skin.sh           saves what it replaces, installs, puts the skin on
#   ~/.local/share/eggentic-try-skin/try-skin.sh --back
#                                   the look and the programs from before
#
# It checks Omarchy first and changes nothing when something is missing. It
# saves only what it replaces: three commands, the panel, the mode wheel and the
# panel's service, in ~/.local/share/eggentic-try-skin/before. Running it again
# installs the newest code and keeps that first copy. The backup of try-all is
# not touched. If a step fails, everything goes back by itself.
set -euo pipefail

SELF="$(readlink -f "${BASH_SOURCE[0]}")"
ROOT="$(cd "$(dirname "$SELF")/.." && pwd)"
DATA="$HOME/.local/share/eggentic-try-skin"
BEFORE="$DATA/before"
CONFIG="${XDG_CONFIG_HOME:-$HOME/.config}"
BIN="$HOME/.local/bin"
UNIT=borderline-panel.service
WHEEL=eggentic.modes
SAVED=(
  "$BIN/borderline-panel" "$BIN/eggentic-egg" "$BIN/eggentic-theme"
  "$CONFIG/omarchy/plugins/borderline.panel" "$CONFIG/omarchy/plugins/$WHEEL"
  "$CONFIG/systemd/user/$UNIT"
)

say() { echo "try-skin: $*"; }
fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# What was saved lies under BEFORE at its own path.
save() {
  local p new="$DATA/before.new"
  rm -rf "$new"
  mkdir -p "$new"
  for p in "${SAVED[@]}"; do
    [[ -e "$p" ]] || continue
    mkdir -p "$new$(dirname "$p")"
    cp -a "$p" "$new$p"
    diff -r "$p" "$new$p" >/dev/null || fail "the copy of $p is not the same. Nothing was changed."
  done
  mv "$new" "$BEFORE"
}

put_back() {
  local p bad=""
  [[ -d "$BEFORE" ]] || fail "the skin was not put on with this command. Nothing was changed."
  # A copy of the command that knows skins, whatever is installed since.
  if [[ -x "$DATA/tool/bin/eggentic-theme" ]]; then
    PATH="$DATA/tool/bin:$PATH" "$DATA/tool/scripts/fit-skins.sh" --back ||
      fail "the skin didn't come off (reason above). Run this again."
  fi
  if [[ ! -e "$BEFORE$CONFIG/omarchy/plugins/$WHEEL" && -e "$CONFIG/omarchy/plugins/$WHEEL" ]]; then
    omarchy plugin disable "$WHEEL" >/dev/null || say "the mode wheel was not switched on"
  fi
  for p in "${SAVED[@]}"; do
    rm -rf "$p"
    [[ ! -e "$BEFORE$p" ]] || cp -a "$BEFORE$p" "$p"
    if [[ -e "$BEFORE$p" ]]; then diff -r "$BEFORE$p" "$p" >/dev/null || bad+=" $p"; fi
  done
  [[ -z "$bad" ]] || fail "not the same as before:$bad. The copies are in $BEFORE."
  systemctl --user daemon-reload
  systemctl --user restart "$UNIT" || say "the panel's service didn't start: journalctl --user -u $UNIT"
  omarchy restart shell || say "the Omarchy shell didn't restart. Log out and in again to see everything as before."
  rm -rf "$DATA"
  say "TRY_SKIN_BACK_OK: the look and the programs from before are back."
}

case "${1:-}" in
  "") ;;
  --back)
    put_back
    exit
    ;;
  *) fail "I only know --back. Nothing was changed." ;;
esac

# Everything that can be known beforehand is checked before anything changes.
UPDATE="Update Omarchy first (its normal update, omarchy update), restart the computer, then run this again. Nothing was changed."
for c in omarchy hyprctl pacman; do command -v "$c" >/dev/null || fail "there is no command $c, so this is not Omarchy. Nothing was changed."; done
hyprctl -j version >/dev/null 2>&1 || fail "Hyprland doesn't answer. Run this in a terminal on the desktop. Nothing was changed."
omarchy-shell shell ping >/dev/null 2>&1 || fail "the Omarchy shell doesn't answer. If the screen is locked, unlock it. Nothing was changed."
for c in go cargo node jq systemctl; do command -v "$c" >/dev/null || fail "$c is not installed. Nothing was changed."; done
[[ -d "$CONFIG/omarchy/plugins/borderline.panel" && -x "$BIN/borderline-panel" ]] ||
  fail "Eggentic's panel is not installed here yet. Nothing was changed."
pacman -Q omarchy-hyprland-titlebars >/dev/null 2>&1 ||
  fail "the package omarchy-hyprland-titlebars is missing. It draws the strips on top of the windows, and Omarchy's update brings it. $UPDATE"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir "$WORK/theme"
echo '<svg xmlns="http://www.w3.org/2000/svg" width="27" height="27"/>' >"$WORK/theme/a.svg"
cat >"$WORK/theme/theme.toml" <<'EOF'
[theme]
name = "Eggentic check"
mode = "dark"
[windows.titlebar]
height = 27
image = "a.svg"
title = true
buttons = []
[windows.frame]
image = "a.svg"
size = 9
slice = 9
repeat = 9
[colors]
background = "#101010"
foreground = "#f0f0f0"
accent = "#8080f0"
red = "#f08080"
green = "#80f080"
yellow = "#f0f080"
blue = "#8080f0"
magenta = "#f080f0"
cyan = "#80f0f0"
EOF
SAID="$(omarchy-theme-unpack --check "$WORK/theme" dark 2>&1)" || SAID="${SAID:-it has no check for themes}"
[[ -z "$SAID" ]] || fail "this Omarchy is too old for the skin; it has to be from 27 December 2026 or later (it said: ${SAID##*$'\n'}). $UPDATE"

# Built before anything changes, and away from /tmp, which can be in memory.
export CARGO_TARGET_DIR="$HOME/.cache/eggentic-try-skin"
trap 'rm -rf "$WORK" "$CARGO_TARGET_DIR"' EXIT
say "building (a few minutes, the fan may turn)"
nice cargo build --release --locked --quiet --manifest-path "$ROOT/theme/Cargo.toml" || fail "the build failed (reason above). Nothing was changed."

mkdir -p "$DATA"
[[ -d "$BEFORE" ]] || save
rm -rf "$DATA/tool"
mkdir -p "$DATA/tool/bin"
cp -a "$ROOT/scripts" "$DATA/tool/"
cp "$CARGO_TARGET_DIR/release/eggentic-theme" "$DATA/tool/bin/"
cp "$SELF" "$DATA/try-skin.sh"
chmod 755 "$DATA/try-skin.sh"

undo_all() {
  local code=$?
  trap - EXIT
  if ((code != 0)); then
    echo "try-skin: it did not work out (reason above). Putting everything back." >&2
    (put_back) || echo "try-skin: not everything went back. Try: $DATA/try-skin.sh --back" >&2
  fi
  rm -rf "$WORK" "$CARGO_TARGET_DIR"
  exit "$code"
}
trap undo_all EXIT
trap 'exit 130' INT TERM HUP

export PATH="$BIN:$PATH"
install -Dm755 "$CARGO_TARGET_DIR/release/eggentic-theme" "$BIN/eggentic-theme"
say "installing the panel, the packs and the creatures"
"$ROOT/scripts/deploy-local.sh"
"$ROOT/scripts/fit-skins.sh"
eggentic-theme skin cozy

say "TRY_SKIN_OK. Back with: $DATA/try-skin.sh --back"
