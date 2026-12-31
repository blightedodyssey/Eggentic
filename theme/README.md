# eggentic-theme

Turns a wallpaper into a dark Omarchy theme folder.

```
eggentic-theme wallpaper <file> [--out DIR] [--name N] [--mode M] [--vibrance N] [--contrast N] [--preset NAME] [--force]
omarchy-theme-set <name>
eggentic-theme mood "WORDS" | last | use NAME | save NAME | list | off
```

`mood` reshapes the theme that is on for a mood you describe; an agent only fills in a few checked values. See [MOODS.md](MOODS.md).

The folder goes to `~/.config/omarchy/themes/<name>` unless `--out` says otherwise, and holds:

- `colors.toml`: `accent`, `cursor`, `foreground`, `background`, `selection_foreground`, `selection_background` and `color0` to `color15`. Omarchy renders the terminal, Hyprland, Waybar, Mako, Walker and the other configs from it.
- `backgrounds/<wallpaper>` and `preview.png` (1800 x 1012, the wallpaper with its palette along the bottom) for the theme picker.
- `hyprland.conf`: the border colours and square corners, popped windows included.
- `hyprland-preview-share-picker.css`: Omarchy's own template with every corner square. It is left out, with a note, when the template is not installed.

Dark only. The five light presets and `--light` are refused, and so is an `--out` that is a Windows drive path such as `C:\x`.

Every text and terminal colour is lifted until it reads on the background: 4.5:1 for the foreground, both accents and colours 1 to 7 and 9 to 15, and 3:1 for colour 8, which Omarchy uses for muted text. On lighter backgrounds colour 8 may go a little past the Terminal Contrast Lock's darkness limit so that it still reads.

The colour engine (modes, sliders, the 26 presets) came from Waifer's theme engine. `tests/extract_parity.rs` checks the extraction byte for byte against fixtures the Go compiler wrote.

```
cargo build --release --manifest-path theme/Cargo.toml   # theme/target/release/eggentic-theme
cargo test --manifest-path theme/Cargo.toml -- --nocapture
```
