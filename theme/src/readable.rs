//! Readability for dark themes that leave Waifer, such as the Omarchy theme folder
//! (`omarchy.rs`). The engine's own output (`wallpaper.rs`, the presets) is left untouched: these
//! rules run only on a copy, so the Windows themes stay byte for byte as they are.
//!
//! A colour that does not read well on the background has its HSL lightness raised in small steps
//! (hue and saturation kept) until its WCAG contrast reaches the floor. On a dark background white
//! always passes, so the loop always ends with a readable colour.

use serde_json::Value;

use crate::color::{from_hsl, luminance, parse_hex, Rgb};
use crate::contrast::{ratio, MAX_DARK_ANSI_LUMINANCE};

/// Body text, the accent and the 14 coloured terminal colours: WCAG AA for normal text.
pub const TEXT_MIN: f64 = 4.5;
/// Bright black (`ansi_8`, comments, hints and Omarchy's "muted" text): AA for large text. It is
/// kept under the Terminal Contrast Lock where the lock allows 3:1; on a lighter background
/// (Nord's, for one) it does not, and readability wins.
pub const DIM_MIN: f64 = 3.0;

/// The terminal colours held to [`TEXT_MIN`]: every one but black (0) and bright black (8).
pub const TEXT_ANSI: [usize; 14] = [1, 2, 3, 4, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15];

/// `c` with its lightness raised until it reaches `min` contrast on the dark `bg`, hue and
/// saturation kept. Colours that already pass come back unchanged.
pub fn lift(c: Rgb, bg: Rgb, min: f64) -> Rgb {
    lift_under(c, bg, min, f64::INFINITY)
}

/// [`lift`] that never goes past `max_lum` relative luminance: it stops at the last step under it.
pub fn lift_under(c: Rgb, bg: Rgb, min: f64, max_lum: f64) -> Rgb {
    if ratio(c, bg) >= min {
        return c;
    }
    let (h, s, l0) = c.hsl();
    let mut best = c;
    for step in 1..=100 {
        let l = l0 + f64::from(step) * 0.01;
        let next = from_hsl(h, s, l);
        if luminance(next) >= max_lum {
            break;
        }
        best = next;
        if ratio(next, bg) >= min || l >= 1.0 {
            break;
        }
    }
    best
}

/// `c` darkened (lightness lowered, hue and saturation kept) until the light `fg` reaches `min`
/// contrast on it. Used for the selection background behind selected text.
pub fn sink(c: Rgb, fg: Rgb, min: f64) -> Rgb {
    let (h, s, l0) = c.hsl();
    let mut out = c;
    let mut step = 0;
    while ratio(fg, out) < min && step < 100 {
        step += 1;
        out = from_hsl(h, s, l0 - f64::from(step) * 0.01);
    }
    out
}

/// One colour that is still too faint on the background.
#[derive(Debug, Clone, PartialEq)]
pub struct Faint {
    pub key: String,
    pub ratio: f64,
    pub min: f64,
}

fn colour(theme: &Value, pointer: &str) -> Result<Rgb, String> {
    let hex = theme.pointer(pointer).and_then(Value::as_str).ok_or_else(|| format!("theme{} is missing", pointer.replace('/', ".")))?;
    parse_hex(hex).map(|(c, _)| c)
}

/// Every text colour of a dark theme that misses its floor on `bg_base`: `fg_primary` and both
/// accents at [`TEXT_MIN`], the 14 coloured terminal colours at [`TEXT_MIN`], and `ansi_8` at
/// [`DIM_MIN`]. Empty means the theme reads well.
pub fn faint(theme: &Value) -> Result<Vec<Faint>, String> {
    let bg = colour(theme, "/semantic/bg_base")?;
    let mut out = Vec::new();
    let mut check = |key: String, c: Rgb, min: f64| {
        let r = ratio(c, bg);
        if r < min {
            out.push(Faint { key, ratio: r, min });
        }
    };
    for k in ["fg_primary", "accent_primary", "accent_secondary"] {
        check(k.to_string(), colour(theme, &format!("/semantic/{k}"))?, TEXT_MIN);
    }
    for i in TEXT_ANSI {
        check(format!("ansi_{i}"), colour(theme, &format!("/ansi/{i}"))?, TEXT_MIN);
    }
    check("ansi_8".into(), colour(theme, "/ansi/8")?, DIM_MIN);
    Ok(out)
}

/// Raises every colour [`faint`] checks until it reads on `bg_base`. Returns a copy; `theme`
/// itself is not changed. A light theme is refused: this is for dark themes only.
pub fn readable(theme: &Value) -> Result<Value, String> {
    if theme.get("dark").and_then(Value::as_bool) != Some(true) {
        return Err("only dark themes are supported".into());
    }
    let mut t = theme.clone();
    let bg = colour(&t, "/semantic/bg_base")?;
    for k in ["fg_primary", "accent_primary", "accent_secondary"] {
        let c = colour(&t, &format!("/semantic/{k}"))?;
        t["semantic"][k] = Value::String(lift(c, bg, TEXT_MIN).hex());
    }
    for i in TEXT_ANSI {
        let c = colour(&t, &format!("/ansi/{i}"))?;
        t["ansi"][i] = Value::String(lift(c, bg, TEXT_MIN).hex());
    }
    let a8 = colour(&t, "/ansi/8")?;
    let locked = lift_under(a8, bg, DIM_MIN, MAX_DARK_ANSI_LUMINANCE);
    let a8 = if ratio(locked, bg) >= DIM_MIN { locked } else { lift(a8, bg, DIM_MIN) };
    t["ansi"][8] = Value::String(a8.hex());
    Ok(t)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::presets;

    #[test]
    fn lift_reaches_the_floor_and_keeps_the_hue() {
        let bg = Rgb::new(0x10, 0x12, 0x18);
        let faint_blue = Rgb::new(0x20, 0x30, 0x80);
        assert!(ratio(faint_blue, bg) < TEXT_MIN);
        let up = lift(faint_blue, bg, TEXT_MIN);
        assert!(ratio(up, bg) >= TEXT_MIN, "{}", up.hex());
        assert!((up.hsl().0 - faint_blue.hsl().0).abs() < 4.0, "hue kept: {} -> {}", faint_blue.hex(), up.hex());
        let fine = Rgb::new(0xee, 0xee, 0xee);
        assert_eq!(lift(fine, bg, TEXT_MIN), fine, "a readable colour is left alone");
    }

    #[test]
    fn lift_under_stays_under_the_lock() {
        let bg = Rgb::new(0x12, 0x12, 0x12);
        let c = lift_under(Rgb::new(0x20, 0x20, 0x20), bg, 20.0, MAX_DARK_ANSI_LUMINANCE);
        assert!(luminance(c) < MAX_DARK_ANSI_LUMINANCE, "{}", c.hex());
    }

    #[test]
    fn sink_gives_the_text_room() {
        let fg = Rgb::new(0xe8, 0xe8, 0xf0);
        let sel = sink(Rgb::new(0xb0, 0xb0, 0xd0), fg, TEXT_MIN);
        assert!(ratio(fg, sel) >= TEXT_MIN, "{}", sel.hex());
    }

    #[test]
    fn readable_refuses_light_themes_and_leaves_the_input_alone() {
        let light = presets::preset("Gruvbox Light").unwrap();
        assert!(readable(&light).is_err());
        let nord = presets::preset("Nord").unwrap();
        let fixed = readable(&nord).unwrap();
        assert_eq!(nord, presets::preset("Nord").unwrap(), "the input is not changed");
        assert_eq!(faint(&fixed).unwrap(), Vec::new());
    }
}
