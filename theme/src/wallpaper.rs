//! A full theme from a wallpaper's dominant colours, ported from `waifer-shell/compiler/theme.go`.
//! The theme is the state's `theme` object as JSON, with the same keys Go writes.
//!
//! Not here yet: Go validates the derived theme (schema rules); that arrives with S8.1.

use std::path::Path;

use serde_json::{json, Value};

use crate::color::{from_hsl, hue_delta, mix, with_alpha, Rgb};
use crate::contrast::lock_dark;
use crate::extract::{extract_swatches, Swatch};
use crate::modes::{HueRule, Style};

fn clamp(v: f64, lo: f64, hi: f64) -> f64 {
    v.min(hi).max(lo)
}

/// Decodes the image, extracts 8 swatches and derives the theme.
pub fn theme_from_wallpaper(path: &Path, dark: bool) -> Result<Value, String> {
    let img = crate::decode::decode_file(path)?;
    from_swatches(&extract_swatches(img.width, img.height, &img.rgba, 8), dark)
}

/// Derives every token from dominant colours: backgrounds from the darkest (or lightest)
/// swatch, accents from the most vivid ones, ANSI hues anchored to the classic positions and
/// nudged toward the accent hue.
pub fn from_swatches(sw: &[Swatch], dark: bool) -> Result<Value, String> {
    from_swatches_styled(sw, dark, &Style::NORMAL)
}

/// Reshapes swatch hues for the mono and analogous modes; `Keep` returns them untouched.
fn reshape(sw: &[Swatch], rule: HueRule) -> Vec<Swatch> {
    let pull = match rule {
        HueRule::Keep => return sw.to_vec(),
        HueRule::Mono => 1.0,
        HueRule::Pull(f) => f,
    };
    let Some(first) = sw.first() else { return Vec::new() };
    let base = first.color.hsl().0;
    sw.iter()
        .map(|s| {
            let (h, sat, l) = s.color.hsl();
            Swatch { color: from_hsl(h + hue_delta(h, base) * pull, sat, l), weight: s.weight }
        })
        .collect()
}

/// `from_swatches` with the knobs of a mode and the sliders. `Style::NORMAL` is Go's result.
pub fn from_swatches_styled(sw: &[Swatch], dark: bool, st: &Style) -> Result<Value, String> {
    let sw = &reshape(sw, st.hue)[..];
    let Some(first) = sw.first() else { return Err("no colours extracted from the wallpaper".into()) };
    let hsl = |s: &Swatch| s.color.hsl();

    // background hue and saturation come from the extreme swatch
    let mut ext = first;
    for s in sw {
        let (l, el) = (hsl(s).2, hsl(ext).2);
        if (dark && l < el) || (!dark && l > el) {
            ext = s;
        }
    }
    let (bh, bs, _) = hsl(ext);
    let bs = bs.min(0.3);
    let c = st.contrast;
    let (bg, surface, fg) = if dark {
        (from_hsl(bh, bs, 0.07 - 0.04 * c), from_hsl(bh, bs, 0.12 - 0.04 * c), from_hsl(bh, 0.1, 0.92 + 0.06 * c))
    } else {
        (from_hsl(bh, bs, 0.95 + 0.04 * c), from_hsl(bh, bs, 0.90 + 0.04 * c), from_hsl(bh, 0.15, 0.12 - 0.08 * c))
    };

    // accents: vividness first, then share of the image
    let score = |s: &Swatch| {
        let (_, sat, l) = hsl(s);
        sat * (1.0 - (l - 0.55).abs() * 1.2) + s.weight * 0.2
    };
    let mut best = 0;
    for (i, s) in sw.iter().enumerate() {
        if score(s) > score(&sw[best]) {
            best = i;
        }
    }
    let (ah, a_sat, _) = hsl(&sw[best]);
    let (lo, hi) = if dark { (0.5, 0.72) } else { (0.32, 0.5) };
    let (s_lo, s_hi) = st.accent_sat;
    let sat_of = |s: f64| clamp(s * (1.0 + st.vibrance), s_lo, s_hi);
    let light = clamp(0.6, lo, hi) + st.accent_light;
    let primary = from_hsl(ah, sat_of(a_sat), light);
    let mut secondary = from_hsl(ah + st.second_hue, sat_of(a_sat), light + st.second_light);
    let mut best_score = -1.0;
    for (i, s) in sw.iter().enumerate() {
        let (h, sat, _) = hsl(s);
        if i == best || hue_delta(ah, h).abs() < 35.0 || sat < 0.15 {
            continue;
        }
        let sc = score(s);
        if sc > best_score {
            best_score = sc;
            secondary = from_hsl(h, sat_of(sat), light);
        }
    }
    Ok(assemble("Wallpaper", dark, bg, surface, fg, primary, secondary, ansi_from(bg, fg, ah, dark, st)))
}

/// Fills the derived tokens (muted text, glass, borders) around the base colours, with the
/// default geometry, motion and font of `schema/state.default.json`.
#[allow(clippy::too_many_arguments)] // mirrors Go's assemble one to one
pub(crate) fn assemble(name: &str, dark: bool, bg: Rgb, surface: Rgb, fg: Rgb, a1: Rgb, a2: Rgb, mut ansi: [Rgb; 16]) -> Value {
    if dark {
        // Terminal Contrast Lock
        for i in [0, 8] {
            ansi[i] = lock_dark(ansi[i], bg);
        }
    }
    json!({
        "name": name,
        "dark": dark,
        "ansi": ansi.iter().map(|c| c.hex()).collect::<Vec<_>>(),
        "semantic": {
            "bg_base": bg.hex(),
            "bg_surface": surface.hex(),
            "bg_glass": with_alpha(bg, 0.72),
            "fg_primary": fg.hex(),
            "fg_muted": mix(fg, bg, 0.45).hex(),
            "accent_primary": a1.hex(),
            "accent_secondary": a2.hex(),
            "border_active": [a1.hex(), a2.hex(), a1.hex()],
            "border_inactive": with_alpha(mix(surface, fg, 0.15), 0.4),
            "border_glass": with_alpha(fg, 0.10),
        },
        "geometry": {
            "gaps_inner": 4, "gaps_outer": 8, "bar_edge_gap": 5, "bar_dot_gap": 6, "bar_height": 34,
            "bar_radius": 13, "border_width": 2, "corner_radius": 8, "border_angle_deg": 45,
        },
        "motion": {
            "anim_duration_ms": 220, "anim_bezier": [0.16, 1.0, 0.3, 1.0], "anim_fps": 60,
            "wm_easing": "EaseOutExpo", "workspace_duration_ms": 350,
        },
        "opacity_active": 1.0,
        "opacity_inactive": 0.92,
        "opacity_shell": 0.85,
        "font": {"family": "JetBrainsMono Nerd Font Propo", "mono": "CaskaydiaCove NFM", "size": 13},
    })
}

/// The 16 terminal colours from classic hue anchors, pulled 12% of the way toward the accent
/// hue so the terminal feels part of the theme.
fn ansi_from(bg: Rgb, fg: Rgb, accent_hue: f64, dark: bool, st: &Style) -> [Rgb; 16] {
    let anchors = [0.0, 125.0, 48.0, 215.0, 300.0, 180.0]; // red green yellow blue magenta cyan
    let (nl, bl) = if dark { (0.58, 0.70) } else { (0.40, 0.32) };
    let mut out = [Rgb::new(0, 0, 0); 16];
    for (i, &h) in anchors.iter().enumerate() {
        let h = h + hue_delta(h, accent_hue) * 0.12;
        let k = st.ansi_sat * (1.0 + st.vibrance);
        out[1 + i] = from_hsl(h, 0.55 * k, nl + st.ansi_light);
        out[9 + i] = from_hsl(h, 0.65 * k, bl + st.ansi_light);
    }
    let (b0, b8, w7, w15) = if dark { (0.08, 0.35, 0.78, fg) } else { (0.9, 0.6, 0.22, bg) };
    out[0] = mix(bg, fg, b0);
    out[8] = mix(bg, fg, b8);
    out[7] = mix(bg, fg, w7);
    out[15] = w15;
    out
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::color::{luminance, parse_hex};

    // Ported from Go's TestFromSwatchesDarkAndLight.
    #[test]
    fn dark_and_light_themes_from_swatches() {
        let sw: Vec<Swatch> = [("#20252f", 0.5), ("#d0502d", 0.2), ("#2d7dd0", 0.2), ("#e8e0d0", 0.1)]
            .iter()
            .map(|(h, w)| Swatch { color: parse_hex(h).unwrap().0, weight: *w })
            .collect();
        for dark in [true, false] {
            let th = from_swatches(&sw, dark).unwrap();
            let col = |k: &str| parse_hex(th["semantic"][k].as_str().unwrap()).unwrap().0;
            assert_eq!(luminance(col("bg_base")) < luminance(col("fg_primary")), dark, "dark={dark}");
            assert_ne!(th["semantic"]["accent_primary"], th["semantic"]["accent_secondary"], "accents should differ");
        }
        assert!(from_swatches(&[], true).is_err());
    }
}
