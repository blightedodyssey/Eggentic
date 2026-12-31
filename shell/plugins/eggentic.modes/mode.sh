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

# The desktop part of a mode: eggentic-theme gives the whole desktop the look
# of the mode, or takes it off again. A mode works without that, so a missing
# or failing eggentic-theme is a note and never an error.
dress() {
  command -v eggentic-theme >/dev/null || return 0
  eggentic-theme skin mode "${1:-off}" >/dev/null || echo "note: the desktop did not change its look" >&2
}

case "${1:-}" in
  get) get ;;
  on)
    [[ "${2:-}" =~ ^[a-z][a-z-]{0,31}$ ]] || fail "a mode is named with small letters and dashes. Nothing was changed."
    put "$MODE_FILE" "$2"
    [[ "$(desktop)" == off ]] || dress "$2"
    ;;
  off)
    before="$(get)"
    rm -f "$MODE_FILE"
    [[ -z "$before" || "$(desktop)" == off ]] || dress off
    ;;
  desktop)
    case "${2:-}" in
      "") desktop ;;
      on | off)
        put "$DESKTOP_FILE" "$2"
        # A mode that is on now follows the switch at once.
        mode="$(get)"
        if [[ -n "$mode" ]]; then
          if [[ "$2" == on ]]; then dress "$mode"; else dress off; fi
        fi
        ;;
      *) fail "desktop is on or off. Nothing was changed." ;;
    esac
    ;;
  *) fail "I know get, on ID, off and desktop on|off. Nothing was changed." ;;
esac
