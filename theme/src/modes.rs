//! Extraction modes and tuning sliders (ticket 10, S10.6). New in Rust, so there is no Go
//! reference except for `Mode::Normal` with neutral sliders, which is `Style::NORMAL` and gives
//! Go's theme byte for byte (the parity test in `tests/extract_parity.rs` holds that).
//!
//! A mode is a preset of [`Style`], the knobs `wallpaper::from_swatches_styled` reads. The
//! sliders are small offsets added on top, and are neutral at 0.

use serde_json::Value;

use crate::extract::Swatch;
use crate::wallpaper::from_swatches_styled;

/// How the swatch hues are reshaped before the theme is derived.
#[derive(Debug, Clone, Copy, PartialEq)]
pub enum HueRule {
    Keep,
    /// Every hue becomes the heaviest swatch's hue.
    Mono,
    /// Every hue moves this fraction of the way (0..1) toward the heaviest swatch's hue.
    Pull(f64),
}

/// The knobs behind the modes. `Style::NORMAL` is exactly Go's behaviour.
#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Style {
    pub hue: HueRule,
    /// Saturation range accents are clamped into (Go: 0.45..0.9).
    pub accent_sat: (f64, f64),
    /// Added to the accent lightness after Go's clamp.
    pub accent_light: f64,
    /// Secondary accent when no other hue is found: hue offset in degrees, lightness offset.
    pub second_hue: f64,
    pub second_light: f64,
    /// Terminal colours: saturation multiplier and lightness offset.
    pub ansi_sat: f64,
    pub ansi_light: f64,
    /// Sliders, -1..1, neutral at 0.
    pub vibrance: f64,
    pub contrast: f64,
}

impl Style {
    pub const NORMAL: Style = Style {
        hue: HueRule::Keep,
        accent_sat: (0.45, 0.9),
        accent_light: 0.0,
        second_hue: 40.0,
        second_light: 0.0,
        ansi_sat: 1.0,
        ansi_light: 0.0,
        vibrance: 0.0,
        contrast: 0.0,
    };
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Mode {
    Normal,
    Monochromatic,
    Analogous,
    Pastel,
    Colourful,
    Muted,
    Bright,
}

impl Mode {
    pub const ALL: [Mode; 7] = [
        Mode::Normal,
        Mode::Monochromatic,
        Mode::Analogous,
        Mode::Pastel,
        Mode::Colourful,
        Mode::Muted,
        Mode::Bright,
    ];

    pub fn name(self) -> &'static str {
        match self {
            Mode::Normal => "normal",
            Mode::Monochromatic => "monochromatic",
            Mode::Analogous => "analogous",
            Mode::Pastel => "pastel",
            Mode::Colourful => "colourful",
            Mode::Muted => "muted",
            Mode::Bright => "bright",
        }
    }

    /// Accepts the names above (and `mono` / `colorful`), any case.
    pub fn parse(s: &str) -> Result<Mode, String> {
        let t = s.trim().to_ascii_lowercase();
        let t = match t.as_str() {
            "mono" => "monochromatic",
            "colorful" => "colourful",
            other => other,
        };
        Mode::ALL
            .into_iter()
            .find(|m| m.name() == t)
            .ok_or_else(|| format!("unknown mode {s:?}; use one of: {}", Mode::ALL.map(Mode::name).join(", ")))
    }

    pub fn style(self) -> Style {
        let n = Style::NORMAL;
        match self {
            Mode::Normal => n,
            Mode::Monochromatic => Style { hue: HueRule::Mono, second_hue: 0.0, second_light: 0.12, ansi_sat: 0.5, ..n },
            Mode::Analogous => Style { hue: HueRule::Pull(0.7), second_hue: 25.0, ..n },
            Mode::Pastel => Style { accent_sat: (0.30, 0.55), accent_light: 0.12, ansi_sat: 0.8, ansi_light: 0.08, ..n },
            Mode::Colourful => Style { accent_sat: (0.70, 1.0), ansi_sat: 1.25, ..n },
            Mode::Muted => Style { accent_sat: (0.20, 0.45), ansi_sat: 0.6, ..n },
            Mode::Bright => Style { accent_sat: (0.55, 1.0), accent_light: 0.08, ansi_light: 0.06, ..n },
        }
    }
}

/// The sliders and the light/dark toggle.
#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Tuning {
    pub dark: bool,
    /// -1 (greyer) to 1 (more saturated accents and terminal colours).
    pub vibrance: f64,
    /// -1 (softer) to 1 (more separation between background and text).
    pub contrast: f64,
}

impl Default for Tuning {
    fn default() -> Self {
        Tuning { dark: true, vibrance: 0.0, contrast: 0.0 }
    }
}

/// Derives a theme from swatches in the given mode with the sliders applied.
pub fn theme_from_swatches_mode(sw: &[Swatch], mode: Mode, t: Tuning) -> Result<Value, String> {
    let style = Style {
        vibrance: t.vibrance.clamp(-1.0, 1.0),
        contrast: t.contrast.clamp(-1.0, 1.0),
        ..mode.style()
    };
    from_swatches_styled(sw, t.dark, &style)
}
