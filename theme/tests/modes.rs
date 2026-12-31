//! Extraction modes and sliders (ticket 10, S10.6). Normal with neutral sliders must equal Go's
//! theme (checked against the S10.5 fixtures). The other modes are new in Rust, so their golden
//! palettes in `fixtures/modes/golden.json` are this crate's own output, not Go's: they catch
//! drift, not wrong taste. Regenerate on purpose with `WAIFER_WRITE_FIXTURES=1 cargo test -p
//! waifer-theme --test modes`, then read the diff.

use std::path::{Path, PathBuf};

use serde_json::{json, Value};
use eggentic_theme::color::{luminance, parse_hex, Rgb};
use eggentic_theme::extract::{extract_swatches, Swatch};
use eggentic_theme::gojson;
use eggentic_theme::modes::{theme_from_swatches_mode, Mode, Tuning};

const WALLPAPERS: [&str; 2] = ["halves", "gradient"];

fn fixtures() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures")
}

fn swatches(name: &str) -> Vec<Swatch> {
    let img = eggentic_theme::decode::decode_file(&fixtures().join(format!("extract/{name}.png"))).unwrap();
    extract_swatches(img.width, img.height, &img.rgba, 8)
}

fn col(th: &Value, k: &str) -> Rgb {
    parse_hex(th["semantic"][k].as_str().unwrap()).unwrap().0
}

fn theme(sw: &[Swatch], mode: Mode, t: Tuning) -> Value {
    theme_from_swatches_mode(sw, mode, t).unwrap()
}

#[test]
fn normal_with_neutral_sliders_is_go() {
    let expected: Value = serde_json::from_str(&std::fs::read_to_string(fixtures().join("extract/expected.json")).unwrap()).unwrap();
    for name in ["halves", "gradient", "noise", "alpha"] {
        let sw = swatches(name);
        for (key, dark) in [("dark", true), ("light", false)] {
            let th = theme(&sw, Mode::Normal, Tuning { dark, ..Tuning::default() });
            assert_eq!(gojson::encode(&th), gojson::encode(&expected[name][key]), "{name} {key}");
        }
    }
}

#[test]
fn golden_palettes_for_every_mode() {
    let mut all = serde_json::Map::new();
    for name in WALLPAPERS {
        let sw = swatches(name);
        let mut per = serde_json::Map::new();
        for mode in Mode::ALL {
            let th = theme(&sw, mode, Tuning::default());
            per.insert(mode.name().into(), json!({"ansi": th["ansi"], "semantic": th["semantic"]}));
        }
        all.insert(name.into(), Value::Object(per));
    }
    let got = gojson::encode(&Value::Object(all));
    let path = fixtures().join("modes/golden.json");
    if std::env::var_os("WAIFER_WRITE_FIXTURES").is_some() {
        std::fs::create_dir_all(path.parent().unwrap()).unwrap();
        std::fs::write(&path, &got).unwrap();
    }
    let want = std::fs::read_to_string(&path).expect("golden.json missing: run once with WAIFER_WRITE_FIXTURES=1");
    assert_eq!(got, want.trim_end(), "palette drifted; rerun with WAIFER_WRITE_FIXTURES=1 if intended");
}

fn sat(c: Rgb) -> f64 {
    c.hsl().1
}

#[test]
fn each_mode_does_what_its_name_says() {
    // Several hues, so mono and analogous have something to pull together.
    let sw: Vec<Swatch> = [("#20252f", 0.4), ("#d0502d", 0.25), ("#2d7dd0", 0.2), ("#4fb04f", 0.15)]
        .iter()
        .map(|(h, w)| Swatch { color: parse_hex(h).unwrap().0, weight: *w })
        .collect();
    let t = Tuning::default();
    let normal = theme(&sw, Mode::Normal, t);
    let spread = |th: &Value| {
        let (a, b) = (col(th, "accent_primary").hsl(), col(th, "accent_secondary").hsl());
        eggentic_theme::color::hue_delta(a.0, b.0).abs()
    };

    let mono = theme(&sw, Mode::Monochromatic, t);
    assert!(spread(&mono) < 1.5, "mono accents share a hue: {}", spread(&mono));
    assert_ne!(mono["semantic"]["accent_primary"], mono["semantic"]["accent_secondary"], "but still differ");

    let analogous = theme(&sw, Mode::Analogous, t);
    assert!(spread(&analogous) <= spread(&normal), "analogous never spreads wider than normal");

    for (mode, higher) in [(Mode::Pastel, false), (Mode::Muted, false), (Mode::Colourful, true)] {
        let th = theme(&sw, mode, t);
        let (s, n) = (sat(col(&th, "accent_primary")), sat(col(&normal, "accent_primary")));
        assert_eq!(s > n, higher, "{} saturation {s} vs normal {n}", mode.name());
    }
    let light = |th: &Value| col(th, "accent_primary").hsl().2;
    assert!(light(&theme(&sw, Mode::Pastel, t)) > light(&normal));
    assert!(light(&theme(&sw, Mode::Bright, t)) > light(&normal));
}

#[test]
fn sliders_move_in_the_named_direction() {
    let sw = swatches("halves");
    let at = |vibrance: f64, contrast: f64, dark: bool| {
        theme(&sw, Mode::Normal, Tuning { dark, vibrance, contrast })
    };
    let (lo, hi) = (at(-0.8, 0.0, true), at(0.8, 0.0, true));
    assert!(sat(col(&hi, "accent_primary")) > sat(col(&lo, "accent_primary")), "vibrance raises saturation");
    let gap = |th: &Value| (luminance(col(th, "fg_primary")) - luminance(col(th, "bg_base"))).abs();
    for dark in [true, false] {
        let (soft, hard) = (at(0.0, -0.8, dark), at(0.0, 0.8, dark));
        assert!(gap(&hard) > gap(&soft), "contrast widens the text/background gap (dark={dark})");
    }
    // out-of-range sliders are clamped, not rejected
    assert_eq!(gojson::encode(&at(5.0, 5.0, true)), gojson::encode(&at(1.0, 1.0, true)));
}

#[test]
fn light_dark_toggle_flips_the_theme_in_every_mode() {
    let sw = swatches("gradient");
    for mode in Mode::ALL {
        let (d, l) = (theme(&sw, mode, Tuning::default()), theme(&sw, mode, Tuning { dark: false, ..Tuning::default() }));
        assert!(luminance(col(&d, "bg_base")) < luminance(col(&d, "fg_primary")), "{} dark", mode.name());
        assert!(luminance(col(&l, "bg_base")) > luminance(col(&l, "fg_primary")), "{} light", mode.name());
    }
}

#[test]
fn mode_names_parse_and_unknown_is_a_plain_error() {
    assert_eq!(Mode::parse("Mono"), Ok(Mode::Monochromatic));
    assert_eq!(Mode::parse(" colorful "), Ok(Mode::Colourful));
    let e = Mode::parse("neon").unwrap_err();
    assert!(e.contains("neon") && e.contains("pastel"), "{e}");
}
