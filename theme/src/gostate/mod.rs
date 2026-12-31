//! The state and theme in the shape the retired Go compiler held them (`waifer-shell/contracts`):
//! `decode` reads JSON with Go's `encoding/json` rules (unknown keys dropped, missing ones zero,
//! names matched ignoring case, the first type error reported in Go's words) and `encode` writes
//! them back field by field, byte for byte as `json.MarshalIndent(v, "", "  ")` did.
//!
//! `waifer-compile` goes through this shape so its `state.json`, its validation and the context
//! its templates see stay what the Go command produced.

mod decode;
pub mod encode;
mod literal;

use std::collections::BTreeMap;

use serde_json::{Map, Value};

pub use decode::{decode_state, decode_theme};

/// `json.MarshalIndent(v, "", "  ")` of a value Go held as `map[string]any` and friends (keys
/// sorted, numbers as float64, `<`, `>` and `&` escaped), plus the newline the compiler added.
pub fn marshal_indent(v: &Value) -> String {
    encode::any(v).indented() + "\n"
}

/// The 16 terminal colour names in index order, for messages.
pub const ANSI_NAMES: [&str; 16] = [
    "black", "red", "green", "yellow", "blue", "magenta", "cyan", "white", "bright_black", "bright_red",
    "bright_green", "bright_yellow", "bright_blue", "bright_magenta", "bright_cyan", "bright_white",
];

#[derive(Debug, Clone, Default, PartialEq)]
pub struct Semantic {
    pub bg_base: String,
    pub bg_surface: String,
    pub bg_glass: String,
    pub fg_primary: String,
    pub fg_muted: String,
    pub accent_primary: String,
    pub accent_secondary: String,
    /// `None` is Go's nil slice, written as `null`.
    pub border_active: Option<Vec<String>>,
    pub border_inactive: String,
    pub border_glass: String,
}

#[derive(Debug, Clone, Copy, Default, PartialEq, Eq)]
pub struct Geometry {
    pub gaps_inner: i64,
    pub gaps_outer: i64,
    pub bar_edge_gap: i64,
    pub bar_dot_gap: i64,
    pub bar_height: i64,
    pub bar_radius: i64,
    pub border_width: i64,
    pub corner_radius: i64,
    pub border_angle_deg: i64,
}

#[derive(Debug, Clone, Default, PartialEq)]
pub struct Motion {
    pub anim_duration_ms: i64,
    pub anim_bezier: [f64; 4],
    pub anim_fps: i64,
    pub wm_easing: String,
    pub workspace_duration_ms: i64,
}

#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Font {
    pub family: String,
    pub mono: String,
    pub size: i64,
}

#[derive(Debug, Clone, Default, PartialEq)]
pub struct Theme {
    pub name: String,
    pub dark: bool,
    pub ansi: [String; 16],
    pub semantic: Semantic,
    pub geometry: Geometry,
    pub motion: Motion,
    pub opacity_active: f64,
    pub opacity_inactive: f64,
    pub opacity_shell: f64,
    pub font: Font,
}

#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Wallpaper {
    pub path: String,
    pub folder: String,
    pub live: bool,
}

/// The optional `wm` block. `None` maps and slices are Go's nil ones, written as `null`.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Wm {
    pub layouts: Option<BTreeMap<String, String>>,
    pub float_exes: Option<Vec<String>>,
    pub pins: Option<BTreeMap<String, Option<Vec<String>>>>,
    pub corners: String,
}

/// `state.json`. The blocks only the daemon reads are carried through as JSON.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct State {
    pub schema: String,
    pub version: i64,
    pub theme: Theme,
    pub wallpaper: Wallpaper,
    pub wm: Option<Wm>,
    pub engines: Option<BTreeMap<String, String>>,
    pub overlays: Option<BTreeMap<String, bool>>,
    pub keybinds: Option<Map<String, Value>>,
    pub rules: Option<Vec<Value>>,
    pub exclusions: Option<Map<String, Value>>,
    pub bar: Option<Map<String, Value>>,
    pub dwm_rules: Option<Vec<Value>>,
}

impl Theme {
    /// The theme as `json.MarshalIndent` wrote it, with no trailing newline.
    pub fn to_json(&self) -> String {
        encode::theme(self).indented()
    }

    /// The theme as JSON numbers and maps, as Go's marshal-then-decode round trip gives it.
    pub fn to_value(&self) -> Value {
        serde_json::from_str(&self.to_json()).expect("the encoder writes valid JSON")
    }
}

impl State {
    /// The state as `json.MarshalIndent` wrote it, with no trailing newline.
    pub fn to_json(&self) -> String {
        encode::state(self).indented()
    }

    /// The map the Go compiler's templates saw: the state marshalled and decoded again, so
    /// unknown keys are gone, omitted fields absent and every number a float.
    pub fn to_value(&self) -> Value {
        serde_json::from_str(&self.to_json()).expect("the encoder writes valid JSON")
    }
}
