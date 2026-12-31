//! Built-in presets. The first four (Monochrome, Nord, Tokyo Night, Catppuccin) are ported
//! unchanged from `waifer-shell/compiler/presets.go`; `tests/presets.rs` compares them with Go's
//! own output. The rest are new here: community palettes typed in from their published values, so
//! treat them as close, not authoritative. Every preset must pass AA contrast for body text; that
//! needed one change: Solarized Light's text is #4a5f66, darker than the official #586e75 (4.39:1).

use serde_json::Value;

use crate::color::parse_hex;
use crate::wallpaper::assemble;

struct Def {
    name: &'static str,
    dark: bool,
    bg: &'static str,
    surface: &'static str,
    fg: &'static str,
    accent: [&'static str; 2],
    ansi: [&'static str; 16],
}

/// How many presets are Go's, in the same order as Go's `PresetNames`.
pub const GO_PRESETS: usize = 4;

const DEFS: [Def; 26] = [
    Def { name: "Monochrome", dark: true, bg: "#0b0b0d", surface: "#161619", fg: "#f2f2f4", accent: ["#ffffff", "#9a9aa2"],
        ansi: ["#1c1c20", "#d08a8e", "#9fc79a", "#e3c48a", "#8aa4d0", "#b79ad0", "#8ac7c4", "#d8d8dc", "#4a4a52", "#e0a4a8", "#b5d8b0", "#efd6a4", "#a6bde0", "#cbb4e0", "#a6dad7", "#f5f5f7"] },
    Def { name: "Nord", dark: true, bg: "#2e3440", surface: "#3b4252", fg: "#d8dee9", accent: ["#88c0d0", "#b48ead"],
        ansi: ["#3b4252", "#bf616a", "#a3be8c", "#ebcb8b", "#81a1c1", "#b48ead", "#88c0d0", "#e5e9f0", "#4c566a", "#bf616a", "#a3be8c", "#ebcb8b", "#81a1c1", "#b48ead", "#8fbcbb", "#eceff4"] },
    Def { name: "Tokyo Night", dark: true, bg: "#1a1b26", surface: "#24283b", fg: "#c0caf5", accent: ["#7aa2f7", "#bb9af7"],
        ansi: ["#15161e", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#a9b1d6", "#414868", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#c0caf5"] },
    Def { name: "Catppuccin", dark: true, bg: "#1e1e2e", surface: "#313244", fg: "#cdd6f4", accent: ["#cba6f7", "#89b4fa"],
        ansi: ["#45475a", "#f38ba8", "#a6e3a1", "#f9e2af", "#89b4fa", "#f5c2e7", "#94e2d5", "#bac2de", "#585b70", "#f38ba8", "#a6e3a1", "#f9e2af", "#89b4fa", "#f5c2e7", "#94e2d5", "#a6adc8"] },
    Def { name: "Gruvbox Dark", dark: true, bg: "#282828", surface: "#3c3836", fg: "#ebdbb2", accent: ["#83a598", "#d3869b"],
        ansi: ["#282828", "#cc241d", "#98971a", "#d79921", "#458588", "#b16286", "#689d6a", "#a89984", "#928374", "#fb4934", "#b8bb26", "#fabd2f", "#83a598", "#d3869b", "#8ec07c", "#ebdbb2"] },
    Def { name: "Gruvbox Light", dark: false, bg: "#fbf1c7", surface: "#ebdbb2", fg: "#3c3836", accent: ["#076678", "#8f3f71"],
        ansi: ["#fbf1c7", "#cc241d", "#98971a", "#d79921", "#458588", "#b16286", "#689d6a", "#7c6f64", "#928374", "#9d0006", "#79740e", "#b57614", "#076678", "#8f3f71", "#427b58", "#3c3836"] },
    Def { name: "Dracula", dark: true, bg: "#282a36", surface: "#44475a", fg: "#f8f8f2", accent: ["#bd93f9", "#ff79c6"],
        ansi: ["#21222c", "#ff5555", "#50fa7b", "#f1fa8c", "#bd93f9", "#ff79c6", "#8be9fd", "#f8f8f2", "#6272a4", "#ff6e6e", "#69ff94", "#ffffa5", "#d6acff", "#ff92df", "#a4ffff", "#ffffff"] },
    Def { name: "Solarized Dark", dark: true, bg: "#002b36", surface: "#073642", fg: "#93a1a1", accent: ["#268bd2", "#d33682"],
        ansi: ["#073642", "#dc322f", "#859900", "#b58900", "#268bd2", "#d33682", "#2aa198", "#eee8d5", "#002b36", "#cb4b16", "#586e75", "#657b83", "#839496", "#6c71c4", "#93a1a1", "#fdf6e3"] },
    Def { name: "Solarized Light", dark: false, bg: "#fdf6e3", surface: "#eee8d5", fg: "#4a5f66", accent: ["#268bd2", "#d33682"],
        ansi: ["#073642", "#dc322f", "#859900", "#b58900", "#268bd2", "#d33682", "#2aa198", "#eee8d5", "#002b36", "#cb4b16", "#586e75", "#657b83", "#839496", "#6c71c4", "#93a1a1", "#fdf6e3"] },
    Def { name: "One Dark", dark: true, bg: "#282c34", surface: "#2c313c", fg: "#abb2bf", accent: ["#61afef", "#c678dd"],
        ansi: ["#3f4451", "#e06c75", "#98c379", "#e5c07b", "#61afef", "#c678dd", "#56b6c2", "#abb2bf", "#4f5666", "#ff7b86", "#b1e18b", "#efbd5d", "#4fa6ed", "#de73ff", "#4cd1e0", "#ffffff"] },
    Def { name: "Rose Pine", dark: true, bg: "#191724", surface: "#1f1d2e", fg: "#e0def4", accent: ["#c4a7e7", "#ebbcba"],
        ansi: ["#26233a", "#eb6f92", "#31748f", "#f6c177", "#9ccfd8", "#c4a7e7", "#ebbcba", "#e0def4", "#6e6a86", "#eb6f92", "#31748f", "#f6c177", "#9ccfd8", "#c4a7e7", "#ebbcba", "#e0def4"] },
    Def { name: "Rose Pine Dawn", dark: false, bg: "#faf4ed", surface: "#fffaf3", fg: "#575279", accent: ["#907aa9", "#d7827e"],
        ansi: ["#f2e9e1", "#b4637a", "#286983", "#ea9d34", "#56949f", "#907aa9", "#d7827e", "#575279", "#9893a5", "#b4637a", "#286983", "#ea9d34", "#56949f", "#907aa9", "#d7827e", "#575279"] },
    Def { name: "Everforest", dark: true, bg: "#2d353b", surface: "#343f44", fg: "#d3c6aa", accent: ["#a7c080", "#7fbbb3"],
        ansi: ["#475258", "#e67e80", "#a7c080", "#dbbc7f", "#7fbbb3", "#d699b6", "#83c092", "#d3c6aa", "#475258", "#e67e80", "#a7c080", "#dbbc7f", "#7fbbb3", "#d699b6", "#83c092", "#d3c6aa"] },
    Def { name: "Kanagawa", dark: true, bg: "#1f1f28", surface: "#2a2a37", fg: "#dcd7ba", accent: ["#7e9cd8", "#957fb8"],
        ansi: ["#090618", "#c34043", "#76946a", "#c0a36e", "#7e9cd8", "#957fb8", "#6a9589", "#c8c093", "#727169", "#e82424", "#98bb6c", "#e6c384", "#7fb4ca", "#938aa9", "#7aa89f", "#dcd7ba"] },
    Def { name: "Nightfox", dark: true, bg: "#192330", surface: "#29394f", fg: "#cdcecf", accent: ["#719cd6", "#9d79d6"],
        ansi: ["#393b44", "#c94f6d", "#81b29a", "#dbc074", "#719cd6", "#9d79d6", "#63cdcf", "#dfdfe0", "#575860", "#d16983", "#8ebaa4", "#e0c989", "#86abdc", "#baa1e2", "#7ad5d6", "#e4e4e5"] },
    Def { name: "Catppuccin Latte", dark: false, bg: "#eff1f5", surface: "#ccd0da", fg: "#4c4f69", accent: ["#8839ef", "#1e66f5"],
        ansi: ["#5c5f77", "#d20f39", "#40a02b", "#df8e1d", "#1e66f5", "#ea76cb", "#179299", "#acb0be", "#6c6f85", "#d20f39", "#40a02b", "#df8e1d", "#1e66f5", "#ea76cb", "#179299", "#bcc0cc"] },
    Def { name: "Catppuccin Frappe", dark: true, bg: "#303446", surface: "#414559", fg: "#c6d0f5", accent: ["#ca9ee6", "#8caaee"],
        ansi: ["#51576d", "#e78284", "#a6d189", "#e5c890", "#8caaee", "#f4b8e4", "#81c8be", "#b5bfe2", "#626880", "#e78284", "#a6d189", "#e5c890", "#8caaee", "#f4b8e4", "#81c8be", "#a5adce"] },
    Def { name: "Catppuccin Macchiato", dark: true, bg: "#24273a", surface: "#363a4f", fg: "#cad3f5", accent: ["#c6a0f6", "#8aadf4"],
        ansi: ["#494d64", "#ed8796", "#a6da95", "#eed49f", "#8aadf4", "#f5bde6", "#8bd5ca", "#b8c0e0", "#5b6078", "#ed8796", "#a6da95", "#eed49f", "#8aadf4", "#f5bde6", "#8bd5ca", "#a5adcb"] },
    Def { name: "Monokai", dark: true, bg: "#272822", surface: "#3e3d32", fg: "#f8f8f2", accent: ["#a6e22e", "#66d9ef"],
        ansi: ["#272822", "#f92672", "#a6e22e", "#f4bf75", "#66d9ef", "#ae81ff", "#a1efe4", "#f8f8f2", "#75715e", "#f92672", "#a6e22e", "#f4bf75", "#66d9ef", "#ae81ff", "#a1efe4", "#f9f8f5"] },
    Def { name: "GitHub Dark", dark: true, bg: "#0d1117", surface: "#161b22", fg: "#c9d1d9", accent: ["#58a6ff", "#bc8cff"],
        ansi: ["#484f58", "#ff7b72", "#3fb950", "#d29922", "#58a6ff", "#bc8cff", "#39c5cf", "#b1bac4", "#6e7681", "#ffa198", "#56d364", "#e3b341", "#79c0ff", "#d2a8ff", "#56d4dd", "#f0f6fc"] },
    Def { name: "GitHub Light", dark: false, bg: "#ffffff", surface: "#f6f8fa", fg: "#24292f", accent: ["#0969da", "#8250df"],
        ansi: ["#24292f", "#cf222e", "#116329", "#4d2d00", "#0969da", "#8250df", "#1b7c83", "#6e7781", "#57606a", "#a40e26", "#1a7f37", "#633c01", "#218bff", "#a475f9", "#3192aa", "#8c959f"] },
    Def { name: "Palenight", dark: true, bg: "#292d3e", surface: "#32364a", fg: "#a6accd", accent: ["#82aaff", "#c792ea"],
        ansi: ["#434759", "#ff5370", "#c3e88d", "#ffcb6b", "#82aaff", "#c792ea", "#89ddff", "#a6accd", "#676e95", "#ff5370", "#c3e88d", "#ffcb6b", "#82aaff", "#c792ea", "#89ddff", "#ffffff"] },
    Def { name: "Synthwave 84", dark: true, bg: "#262335", surface: "#34294f", fg: "#f0eff1", accent: ["#ff7edb", "#36f9f6"],
        ansi: ["#262335", "#fe4450", "#72f1b8", "#fede5d", "#36f9f6", "#ff7edb", "#03edf9", "#ffffff", "#495495", "#fe4450", "#72f1b8", "#f97e72", "#36f9f6", "#ff7edb", "#03edf9", "#ffffff"] },
    Def { name: "Horizon", dark: true, bg: "#1c1e26", surface: "#232530", fg: "#cbced0", accent: ["#26bbd9", "#ee64ac"],
        ansi: ["#16161c", "#e95678", "#29d398", "#fab795", "#26bbd9", "#ee64ac", "#59e1e3", "#d5d8da", "#5b5858", "#ec6a88", "#3fdaa4", "#fbc3a7", "#3fc4de", "#f075b5", "#6be4e6", "#d5d8da"] },
    Def { name: "Oxocarbon", dark: true, bg: "#161616", surface: "#262626", fg: "#f2f4f8", accent: ["#33b1ff", "#ff7eb6"],
        ansi: ["#262626", "#ee5396", "#42be65", "#ffe97b", "#33b1ff", "#ff7eb6", "#08bdba", "#dde1e6", "#393939", "#ee5396", "#42be65", "#ffe97b", "#33b1ff", "#ff7eb6", "#3ddbd9", "#ffffff"] },
    Def { name: "Moonfly", dark: true, bg: "#080808", surface: "#1c1c1c", fg: "#bdbdbd", accent: ["#80a0ff", "#cf87e8"],
        ansi: ["#323437", "#ff5454", "#8cc85f", "#e3c78a", "#80a0ff", "#cf87e8", "#79dac8", "#c6c6c6", "#949494", "#ff5189", "#36c692", "#c2c292", "#74b2ff", "#ae81ff", "#85dc85", "#e4e4e4"] },
];

/// Preset names in picker order (Go's four first).
pub fn names() -> Vec<&'static str> {
    DEFS.iter().map(|d| d.name).collect()
}

/// The theme (state `theme` object) of a preset. Names match case-insensitively, ignoring spaces,
/// dashes and underscores, as in Go.
pub fn preset(name: &str) -> Result<Value, String> {
    let norm = |s: &str| s.chars().filter(|c| !matches!(c, ' ' | '-' | '_')).collect::<String>().to_lowercase();
    let want = norm(name);
    let Some(d) = DEFS.iter().find(|d| norm(d.name) == want) else {
        return Err(format!("unknown preset {name:?} (have {})", names().join(", ")));
    };
    let hex = |s: &str| parse_hex(s).expect("built-in preset colours are valid").0;
    Ok(assemble(d.name, d.dark, hex(d.bg), hex(d.surface), hex(d.fg), hex(d.accent[0]), hex(d.accent[1]), d.ansi.map(hex)))
}
