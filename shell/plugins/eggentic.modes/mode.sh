#!/usr/bin/env bash
# Which Eggentic mode is on. Only one is on at a time, and none at first.
#
#   mode.sh get              prints the mode that is on, or nothing
#   mode.sh on ID            puts ID on, and so leaves the one before
#   mode.sh off              leaves the mode that is on
#   mode.sh desktop on|off   whether a mode also changes the whole desktop
#   mode.sh desktop          prints on or off
#
# The state is two small files in $XDG_STATE_HOME/eggentic/. Nothing runs
# after this has written them.
set -euo pipefail

STATE="${XDG_STATE_HOME:-$HOME/.local/state}/eggentic"
MODE_FILE="$STATE/mode"
DESKTOP_FILE="$STATE/mode-desktop"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# A file is written next to its place and moved there, so that a reader never
# sees half of it.
put() {
  mkdir -p "$STATE"
  printf '%s\n' "$2" >"$1.new"
  mv -f "$1.new" "$1"
}

get() { [[ -f "$MODE_FILE" ]] && sed -n '1p' "$MODE_FILE" || true; }

desktop() { [[ "$(sed -n '1p' "$DESKTOP_FILE" 2>/dev/null)" == off ]] && echo off || echo on; }

# The hook for the desktop part of a mode: what a mode does to the whole
# desktop goes here, once the skins are planned. It gets the new mode and the
# one before, either of them "" for none, and is skipped while the desktop
# part is switched off.
apply_desktop() {
  [[ "$(desktop)" == on ]] || return 0
  : "$1" "$2"
}

case "${1:-}" in
  get) get ;;
  on)
    [[ "${2:-}" =~ ^[a-z][a-z-]{0,31}$ ]] || fail "a mode is named with small letters and dashes. Nothing was changed."
    before="$(get)"
    put "$MODE_FILE" "$2"
    apply_desktop "$2" "$before"
    ;;
  off)
    before="$(get)"
    rm -f "$MODE_FILE"
    [[ -z "$before" ]] || apply_desktop "" "$before"
    ;;
  desktop)
    case "${2:-}" in
      "") desktop ;;
      on | off) put "$DESKTOP_FILE" "$2" ;;
      *) fail "desktop is on or off. Nothing was changed." ;;
    esac
    ;;
  *) fail "I know get, on ID, off and desktop on|off. Nothing was changed." ;;
esac
