#!/usr/bin/env bash
# A cat on the window you use, for ten minutes at most. This shows whether
# creatures can stand on windows before anything of that is built. It installs
# nothing and changes nothing. End it with Ctrl+C.
#
#   ./scripts/creature-test.sh
set -uo pipefail

FILE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/creature-test.qml"
command -v quickshell >/dev/null || { echo "FAIL: quickshell is not here. Nothing was changed." >&2; exit 1; }

cat <<'TEXT'
A cat stands on the window you use, and waves. Please try:

  1. Click and scroll right on the cat. The window under it has to react.
  2. Go to another window. The cat follows and says hello.
  3. Super+T makes a window float. Drag it: the cat follows, a little late.
  4. Super+F, full screen: the cat is gone. Super+F again: it is back.
  5. Go to another workspace: it stands on the window there, or is gone.

Then press Ctrl+C in this terminal.

TEXT

trap : INT # Ctrl+C ends the cat, and the numbers below still come
start=$SECONDS
quickshell -n -p "$FILE"
ran=$((SECONDS - start))
# User and system time of everything this script ran, in seconds.
# `times` has to run in this shell itself: a pipe would count its own.
spent="$(mktemp)"
times >"$spent"
used="$(sed -n 2p "$spent" | tr ms ' ' | LC_ALL=C awk '{ printf "%.1f", $1 * 60 + $2 + $3 * 60 + $4 }')"
rm -f "$spent"
echo
if ((ran < 20)); then
  echo "It ran for $ran seconds. For a good number it needs a few minutes."
else
  echo "It ran for $ran seconds and used $used seconds of the processor ($(LC_ALL=C awk "BEGIN { printf \"%.1f\", 100 * $used / $ran }")% of one core). Under 1% is good."
fi
