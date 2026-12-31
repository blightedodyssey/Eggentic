# Omarchy colour fixtures

Each folder is one built-in theme of Omarchy: `quattro/` from branch quattro, `v3/` from release 3.8.4 (the old kind, with `color0` to `color15`). `SOURCE` names the exact commit and tag.

- `colors.toml`: the theme's palette as `omarchy-theme-set` stages it (for a theme with only a `theme.toml`, what `omarchy-theme-unpack --colors` gives).
- `light.mode`: there when the theme had one.
- `from`: which file the palette came from.
- `resolved.tsv`: what quattro's `omarchy-theme-color --file colors.toml --all` printed for it, which is what Omarchy fills its templates from.

`make.sh QUATTRO_CHECKOUT OLD_CHECKOUT .` makes them all again (it needs Go and Python 3).

The theme colours are Omarchy's, from <https://github.com/basecamp/omarchy>, MIT licensed (Copyright (c) David Heinemeier Hansson).
