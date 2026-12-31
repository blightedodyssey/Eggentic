//! Eggentic's wallpaper theme command: a wallpaper in, a dark Omarchy theme folder out.
//!
//! The colour engine (`extract`, `modes`, `presets`, `wallpaper`, `contrast`, `readable`) came
//! from Waifer's theme engine; `gojson` and `gostate` are kept so the extraction stays checked
//! byte for byte against the fixtures the Go compiler wrote. [`omarchy`] writes the folder.
//! [`mood`] reshapes the current theme from a few checked values that an agent fills in.

pub mod color;
pub mod contrast;
pub mod decode;
pub mod env;
pub mod extract;
pub mod gojson;
pub mod gostate;
pub mod modes;
pub mod mood;
pub mod omarchy;
pub mod omarchy_colors;
pub mod presets;
pub mod readable;
pub mod skin;
pub mod wallpaper;
