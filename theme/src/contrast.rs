//! Contrast rules. The Terminal Contrast Lock is ported from `waifer-shell/compiler/contrast.go`;
//! WCAG contrast ratios and grades for a theme's text and background pairs are new in Rust.

use serde_json::Value;

use crate::color::{luminance, mix, parse_hex, Rgb};

/// In a dark theme `ansi_0` (black) and `ansi_8` (bright black) must stay under this relative
/// luminance, or TUI panels that paint them as backgrounds lose contrast against their text.
pub const MAX_DARK_ANSI_LUMINANCE: f64 = 0.18;

/// Pulls `c` toward `bg` until its luminance is under the lock (at most 40 steps).
pub fn lock_dark(mut c: Rgb, bg: Rgb) -> Rgb {
    for _ in 0..40 {
        if luminance(c) < MAX_DARK_ANSI_LUMINANCE {
            break;
        }
        c = mix(c, bg, 0.15);
    }
    c
}

/// Reports a dark theme (the state's `theme` object) whose black or bright black is too light,
/// with Go's message. Unreadable colours are left to schema validation, as in Go.
pub fn check_contrast(theme: &Value) -> Result<(), String> {
    if theme.get("dark").and_then(Value::as_bool) != Some(true) {
        return Ok(());
    }
    for i in [0, 8] {
        let Some(hex) = theme.get("ansi").and_then(|a| a.get(i)).and_then(Value::as_str) else { continue };
        let Ok((c, _)) = parse_hex(hex) else { continue };
        let l = luminance(c);
        if l >= MAX_DARK_ANSI_LUMINANCE {
            return Err(format!(
                "ansi_{i} ({hex}) luminance {l:.2} must stay under {MAX_DARK_ANSI_LUMINANCE:.2} in a dark theme"
            ));
        }
    }
    Ok(())
}

/// WCAG 2 contrast ratio between two opaque colours, 1..21.
pub fn ratio(a: Rgb, b: Rgb) -> f64 {
    let (la, lb) = (luminance(a), luminance(b));
    (la.max(lb) + 0.05) / (la.min(lb) + 0.05)
}

/// WCAG 2 level for normal text: AAA at 7:1, AA at 4.5:1, AA large (large or bold text only)
/// at 3:1.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Grade {
    Aaa,
    Aa,
    AaLarge,
    Fail,
}

impl Grade {
    pub fn of(ratio: f64) -> Self {
        match ratio {
            r if r >= 7.0 => Self::Aaa,
            r if r >= 4.5 => Self::Aa,
            r if r >= 3.0 => Self::AaLarge,
            _ => Self::Fail,
        }
    }

    pub fn label(self) -> &'static str {
        match self {
            Self::Aaa => "AAA",
            Self::Aa => "AA",
            Self::AaLarge => "AA large",
            Self::Fail => "fail",
        }
    }
}

/// One graded foreground and background pair, by semantic key.
#[derive(Debug, Clone, PartialEq)]
pub struct PairGrade {
    pub fg: &'static str,
    pub bg: &'static str,
    pub ratio: f64,
    pub grade: Grade,
}

/// The text colours graded against each opaque background. `bg_glass` is left out: what shows
/// through it depends on the wallpaper.
pub const TEXT_KEYS: [&str; 4] = ["fg_primary", "fg_muted", "accent_primary", "accent_secondary"];
pub const BACKGROUND_KEYS: [&str; 2] = ["bg_base", "bg_surface"];

/// Grades every text key on every background key of a theme's `semantic` block. Alpha is
/// ignored (the colours are drawn opaque). A missing or unreadable colour is an error naming it.
pub fn grade_pairs(theme: &Value) -> Result<Vec<PairGrade>, String> {
    let colour = |key: &str| -> Result<Rgb, String> {
        let hex = theme
            .pointer(&format!("/semantic/{key}"))
            .and_then(Value::as_str)
            .ok_or_else(|| format!("theme.semantic.{key} is missing"))?;
        parse_hex(hex).map(|(c, _)| c).map_err(|_| format!("theme.semantic.{key} ({hex}) is not #rrggbb or #rrggbbaa"))
    };
    let mut out = Vec::new();
    for bg in BACKGROUND_KEYS {
        let b = colour(bg)?;
        for fg in TEXT_KEYS {
            let r = ratio(colour(fg)?, b);
            out.push(PairGrade { fg, bg, ratio: r, grade: Grade::of(r) });
        }
    }
    Ok(out)
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn default_theme() -> Value {
        let path = std::path::Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures/default-theme.json");
        let v: Value = serde_json::from_str(&std::fs::read_to_string(path).unwrap()).unwrap();
        v["theme"].clone()
    }

    // Values printed by Go's lockDark.
    #[test]
    fn lock_dark_matches_go() {
        assert_eq!(lock_dark(Rgb::new(192, 192, 192), Rgb::new(46, 52, 64)).hex(), "#6f7279");
        assert_eq!(lock_dark(Rgb::new(255, 255, 255), Rgb::new(0, 0, 0)).hex(), "#717171");
    }

    // Like Go's TestRenderRejectsALightBlackInADarkTheme.
    #[test]
    fn rejects_a_light_black_in_a_dark_theme_only() {
        let mut t = default_theme();
        assert_eq!(check_contrast(&t), Ok(()));
        t["ansi"][8] = json!("#c0c0c0");
        let err = check_contrast(&t).unwrap_err();
        assert_eq!(err, "ansi_8 (#c0c0c0) luminance 0.53 must stay under 0.18 in a dark theme");
        t["dark"] = json!(false);
        assert_eq!(check_contrast(&t), Ok(()), "a light theme is not locked");
    }

    #[test]
    fn ratio_and_grades_follow_wcag() {
        let (black, white) = (Rgb::new(0, 0, 0), Rgb::new(255, 255, 255));
        assert!((ratio(black, white) - 21.0).abs() < 1e-12);
        assert_eq!(ratio(white, white), 1.0);
        // #767676 on white is the classic 4.54:1, just over AA.
        let grey = ratio(Rgb::new(0x76, 0x76, 0x76), white);
        assert!((grey - 4.54).abs() < 0.01, "{grey}");
        let grades = [(7.0, "AAA"), (6.99, "AA"), (4.5, "AA"), (4.49, "AA large"), (3.0, "AA large"), (2.99, "fail")];
        for (r, want) in grades {
            assert_eq!(Grade::of(r).label(), want, "{r}");
        }
    }

    #[test]
    fn grades_every_text_and_background_pair() {
        let mut t = default_theme();
        let pairs = grade_pairs(&t).unwrap();
        assert_eq!(pairs.len(), TEXT_KEYS.len() * BACKGROUND_KEYS.len());
        let body = pairs.iter().find(|p| p.fg == "fg_primary" && p.bg == "bg_base").unwrap();
        assert_eq!(body.grade, Grade::Aaa, "the default body text is AAA ({:.2})", body.ratio);
        t["semantic"]["fg_muted"] = json!("nope");
        assert_eq!(grade_pairs(&t).unwrap_err(), "theme.semantic.fg_muted (nope) is not #rrggbb or #rrggbbaa");
    }
}
