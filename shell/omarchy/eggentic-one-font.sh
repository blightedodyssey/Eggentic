#!/usr/bin/env bash
# One coding font for the whole Omarchy shell: the bar, menus, panels and
# notifications. scripts/look.sh puts this file into
# ~/.config/omarchy/hooks/font-set.d/, so that `omarchy font set NAME` brings
# the shell along to the new font, and takes it away again with --back.
#
#   eggentic-one-font.sh NAME   the shell's text in NAME
#   eggentic-one-font.sh ""     the shell's text as Omarchy has it by itself
#
# It writes one line, `family = "NAME"` under [font], into the person's
# ~/.config/omarchy/shell.toml, the same file in which Omarchy keeps the text
# size, and changes nothing else in it. Omarchy's shell reads that file again
# by itself.
set -euo pipefail

FILE="${HOME}/.config/omarchy/shell.toml"
NAME="${1-}"

# Omarchy's shell reads a value only between quotes that it doesn't contain.
if [[ -n "$NAME" ]] && { ((${#NAME} > 100)) || [[ ! "$NAME" =~ ^[[:alnum:]][[:alnum:]\ ._+-]*$ ]]; }; then
  echo "eggentic-one-font: '$NAME' doesn't look like the name of a font. Nothing was changed." >&2
  exit 1
fi

[[ -n "$NAME" || -f "$FILE" ]] || exit 0
mkdir -p "$(dirname "$FILE")"
touch "$FILE"

tmp="$(mktemp "$FILE.XXXXXX")"
trap 'rm -f "$tmp"' EXIT
awk -v name="$NAME" '
  function emit() { if (name != "") print "family = \"" name "\""; done = 1 }
  /^[[:space:]]*\[/ {
    if (in_font && !done) emit()
    in_font = ($0 ~ /^[[:space:]]*\[font\]([[:space:]]|#|$)/)
    print
    next
  }
  in_font && /^[[:space:]]*family[[:space:]]*=/ { if (!done) emit(); next }
  { print }
  END {
    if (in_font && !done) emit()
    if (!done && name != "") {
      if (NR > 0) print ""
      print "[font]"
      emit()
    }
  }
' "$FILE" >"$tmp"
# Into the same file, so that a link stays a link.
cat "$tmp" >"$FILE"
