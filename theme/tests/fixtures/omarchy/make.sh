#!/usr/bin/env bash
# Writes the Omarchy colour fixtures: each built-in theme's colors.toml as
# Omarchy stages it, and the palette Omarchy's own resolver makes from it.
#
#   make.sh QUATTRO_CHECKOUT OLD_CHECKOUT OUT
#
# QUATTRO_CHECKOUT is basecamp/omarchy on branch quattro, OLD_CHECKOUT a 3.x
# release (v3.8.4, whose themes are the old kind with color0 to color15).
# Both kinds are resolved by quattro's resolver, `omarchy-theme-color --all`
# (cmd/omarchy-theme/color.go), because that is what reads them on quattro. A
# theme that has only a theme.toml gets its colors.toml from quattro's
# `omarchy-theme-unpack --colors`, as omarchy-theme-set stages it.
set -euo pipefail
Q="$(cd "$1" && pwd)"; OLD="$(cd "$2" && pwd)"; OUT="$3"
BIN="$(mktemp -d)"; trap 'rm -rf -- "$BIN"' EXIT
(cd "$Q/cmd/omarchy-theme" && go build -o "$BIN/omarchy-theme-core" .)
rm -rf -- "$OUT/quattro" "$OUT/v3"
one() {
  local src="$1" dst="$2"
  mkdir -p "$dst"
  if [[ -f "$src/theme.toml" ]]; then
    OMARCHY_PATH="$Q" python3 -I "$Q/bin/omarchy-theme-unpack" --colors "$src/theme.toml" >"$dst/colors.toml"
    echo "theme.toml" >"$dst/from"
  else
    cp "$src/colors.toml" "$dst/colors.toml"
    echo "colors.toml" >"$dst/from"
  fi
  [[ ! -f "$src/light.mode" ]] || : >"$dst/light.mode"
  "$BIN/omarchy-theme-core" color --file "$dst/colors.toml" --all | LC_ALL=C sort >"$dst/resolved.tsv"
}
for t in "$Q"/themes/*/; do one "$t" "$OUT/quattro/$(basename "$t")"; done
for t in "$OLD"/themes/*/; do [[ -f "$t/colors.toml" ]] && one "$t" "$OUT/v3/$(basename "$t")"; done
{
  echo "quattro $(git -C "$Q" rev-parse HEAD)"
  echo "v3 $(git -C "$OLD" describe --tags 2>/dev/null || git -C "$OLD" rev-parse HEAD)"
} >"$OUT/SOURCE"
echo "$(ls "$OUT/quattro" | wc -l) quattro themes, $(ls "$OUT/v3" | wc -l) old-kind themes"
