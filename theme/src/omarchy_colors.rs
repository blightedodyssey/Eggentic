//! How Omarchy reads a `colors.toml`, both kinds: the old one with `color0` to `color15`
//! (Omarchy 3.x) and the new one with names such as `muted`, `red` and `bright_red` (Omarchy
//! quattro). This is a line-for-line copy of Omarchy's own resolver, not a guess:
//! `parseColorsFile`, `resolveColors` and `mixColorInt` in `cmd/omarchy-theme/color.go` on the
//! quattro branch, which is what `omarchy-theme-color --all` prints and what every template is
//! filled from. `tests/omarchy_colors.rs` checks it against that command's output for every
//! built-in theme of quattro and of 3.8.4.
//!
//! The terminal colours on quattro:
//!
//! | ANSI | name | | ANSI | name |
//! | --- | --- | --- | --- | --- |
//! | color0 | background | | color8 | muted |
//! | color1 | red | | color9 | bright_red |
//! | color2 | green | | color10 | bright_green |
//! | color3 | yellow | | color11 | bright_yellow |
//! | color4 | blue | | color12 | bright_blue |
//! | color5 | magenta | | color13 | bright_magenta |
//! | color6 | cyan | | color14 | bright_cyan |
//! | color7 | foreground | | color15 | bright_foreground |
//!
//! A name the theme leaves out falls back the way Omarchy's does: to the old `colorN` key, then
//! to a shade mixed from a neighbour (a missing `bright_red` is `red` mixed 20% towards white).
//! `background` and `foreground` always win over `color0` and `color7`, and the cursor is always
//! `bright_foreground`.

use std::collections::HashMap;

use crate::color::{parse_hex, Rgb};
use crate::omarchy::Palette;

/// Omarchy's legacy short names, kept in step with the long ones.
const LEGACY_PALETTE_ALIASES: [(&str, &str); 8] = [
    ("background", "bg"),
    ("dark_background", "dark_bg"),
    ("darker_background", "darker_bg"),
    ("lighter_background", "lighter_bg"),
    ("foreground", "fg"),
    ("dark_foreground", "dark_fg"),
    ("light_foreground", "light_fg"),
    ("bright_foreground", "bright_fg"),
];

/// A name the theme leaves out takes the old ANSI key's colour.
const LEGACY_ANSI_TO_SEMANTIC: [(&str, &str); 12] = [
    ("red", "color1"),
    ("green", "color2"),
    ("yellow", "color3"),
    ("blue", "color4"),
    ("magenta", "color5"),
    ("cyan", "color6"),
    ("bright_red", "color9"),
    ("bright_green", "color10"),
    ("bright_yellow", "color11"),
    ("bright_blue", "color12"),
    ("bright_magenta", "color13"),
    ("bright_cyan", "color14"),
];

/// An ANSI key the theme leaves out takes the name's colour.
pub const SEMANTIC_TO_ANSI: [(&str, &str); 16] = [
    ("color0", "background"),
    ("color1", "red"),
    ("color2", "green"),
    ("color3", "yellow"),
    ("color4", "blue"),
    ("color5", "magenta"),
    ("color6", "cyan"),
    ("color7", "foreground"),
    ("color8", "muted"),
    ("color9", "bright_red"),
    ("color10", "bright_green"),
    ("color11", "bright_yellow"),
    ("color12", "bright_blue"),
    ("color13", "bright_magenta"),
    ("color14", "bright_cyan"),
    ("color15", "bright_foreground"),
];

fn valid_key(k: &str) -> bool {
    !k.is_empty() && k.bytes().all(|b| b.is_ascii_alphanumeric() || b == b'_' || b == b'-')
}

fn valid_value(v: &str) -> bool {
    v.bytes().all(|b| b.is_ascii_alphanumeric() || b"#(),._+/% -".contains(&b))
}

/// The key and value pairs of a `colors.toml`, read as Omarchy's `parseColorsFile` reads them:
/// `key = value` lines, the value between the first two quotes when it has any, keys and values
/// with other characters left out. Later lines win.
pub fn parse(text: &str) -> Vec<(String, String)> {
    let mut out = Vec::new();
    for line in text.lines() {
        let (key, value) = line.split_once('=').unwrap_or((line, ""));
        let key: String = key.chars().filter(|c| !matches!(c, '"' | '\'' | ' ')).collect();
        if key.is_empty() || key.starts_with('#') {
            continue;
        }
        let value = match value.find(['"', '\'']) {
            Some(i) => {
                let rest = &value[i + 1..];
                match rest.find(['"', '\'']) {
                    Some(end) => &rest[..end],
                    None => rest,
                }
            }
            None => value.trim(),
        };
        if valid_key(&key) && valid_value(value) {
            out.push((key, value.to_string()));
        }
    }
    out
}

fn hex6(s: &str) -> Option<(i64, i64, i64)> {
    let s = s.strip_prefix('#').unwrap_or(s);
    if s.len() != 6 || !s.bytes().all(|b| b.is_ascii_hexdigit()) {
        return None;
    }
    let n = |i: usize| i64::from_str_radix(&s[i..i + 2], 16).unwrap_or(0);
    Some((n(0), n(2), n(4)))
}

fn atoi0(s: &str) -> i64 {
    s.parse().unwrap_or(0)
}

/// Omarchy's `mixColorInt`: `start` moved `amount` (such as `"20%"`) towards `end`, rounded the
/// same way. A colour that isn't `#rrggbb` counts as black.
pub fn mix_int(start: &str, end: &str, amount: &str) -> String {
    let (sr, sg, sb) = hex6(start).unwrap_or((0, 0, 0));
    let (er, eg, eb) = hex6(end).unwrap_or((0, 0, 0));
    let (is_pct, amount) = match amount.strip_suffix('%') {
        Some(a) => (true, a),
        None => (false, amount),
    };
    let mut scaled = if is_pct {
        match amount.split_once('.') {
            Some((i, f)) => atoi0(i) * 100 + atoi0(&format!("{f}00")[..2]),
            None => atoi0(amount) * 100,
        }
    } else if let Some((i, f)) = amount.split_once('.') {
        let s = atoi0(i) * 10000 + atoi0(&format!("{f}0000")[..4]);
        if s > 10000 {
            s / 100
        } else {
            s
        }
    } else {
        let s = atoi0(amount) * 100;
        if s == 100 {
            10000
        } else {
            s
        }
    };
    scaled = scaled.clamp(0, 10000);
    let m = |s: i64, e: i64| (s * (10000 - scaled) + e * scaled + 5000) / 10000;
    format!("#{:02x}{:02x}{:02x}", m(sr, er), m(sg, eg), m(sb, eb))
}

/// Omarchy's `resolveColors`: every name and ANSI key filled in from what the theme gives.
/// `light_mode_file` says whether a `light.mode` file is beside the `colors.toml`.
pub fn resolve(pairs: &[(String, String)], light_mode_file: bool) -> HashMap<String, String> {
    let mut c: HashMap<String, String> = HashMap::new();
    for (k, v) in pairs {
        c.insert(k.clone(), v.clone());
    }
    let get = |c: &HashMap<String, String>, k: &str| c.get(k).cloned().unwrap_or_default();
    let alias = |c: &mut HashMap<String, String>, key: &str, fallback: &str| {
        if get(c, key).is_empty() {
            let v = get(c, fallback);
            c.insert(key.to_string(), v);
        }
    };
    let or = |c: &HashMap<String, String>, keys: &[&str]| keys.iter().map(|k| get(c, k)).find(|v| !v.is_empty()).unwrap_or_default();
    let set_if_empty = |c: &mut HashMap<String, String>, key: &str, v: String| {
        if get(c, key).is_empty() {
            c.insert(key.to_string(), v);
        }
    };

    for (k, legacy) in LEGACY_PALETTE_ALIASES {
        alias(&mut c, k, legacy);
    }
    alias(&mut c, "background", "color0");
    alias(&mut c, "foreground", "color7");
    if !get(&c, "background").is_empty() {
        let v = get(&c, "background");
        c.insert("color0".into(), v);
    }
    if !get(&c, "foreground").is_empty() {
        let v = get(&c, "foreground");
        c.insert("color7".into(), v);
    }
    for (k, ansi) in LEGACY_ANSI_TO_SEMANTIC {
        alias(&mut c, k, ansi);
    }
    alias(&mut c, "magenta", "purple");
    alias(&mut c, "bright_magenta", "bright_purple");

    let v = or(&c, &["color7", "foreground"]);
    set_if_empty(&mut c, "light_foreground", v);
    let v = or(&c, &["color15", "foreground"]);
    set_if_empty(&mut c, "bright_foreground", v);
    let v = get(&c, "bright_foreground");
    c.insert("cursor".into(), v);
    let v = or(&c, &["color0", "background"]);
    set_if_empty(&mut c, "lighter_background", v);
    let v = or(&c, &["color8", "foreground"]);
    set_if_empty(&mut c, "dark_foreground", v);
    let v = or(&c, &["color8", "dark_foreground"]);
    set_if_empty(&mut c, "muted", v);
    let v = or(&c, &["selection_background", "color8", "color0", "background"]);
    set_if_empty(&mut c, "selection", v);
    let v = get(&c, "selection");
    set_if_empty(&mut c, "selection_background", v);
    let v = get(&c, "bright_foreground");
    set_if_empty(&mut c, "selection_foreground", v);
    let v = get(&c, "yellow");
    set_if_empty(&mut c, "orange", v);
    let v = mix_int(&get(&c, "orange"), "#000000", "50%");
    set_if_empty(&mut c, "brown", v);

    let v = mix_int(&get(&c, "background"), "#000000", "25%");
    set_if_empty(&mut c, "dark_background", v);
    let v = mix_int(&get(&c, "background"), "#000000", "50%");
    set_if_empty(&mut c, "darker_background", v);
    for hue in ["red", "yellow", "green", "cyan", "blue", "magenta"] {
        let v = mix_int(&get(&c, hue), "#ffffff", "20%");
        set_if_empty(&mut c, &format!("bright_{hue}"), v);
    }
    alias(&mut c, "purple", "magenta");
    alias(&mut c, "bright_purple", "bright_magenta");

    for (ansi, name) in SEMANTIC_TO_ANSI {
        alias(&mut c, ansi, name);
    }
    alias(&mut c, "accent", "color4");

    for (k, legacy) in LEGACY_PALETTE_ALIASES {
        if !get(&c, k).is_empty() {
            let v = get(&c, k);
            c.insert(legacy.to_string(), v);
        }
    }

    alias(&mut c, "mode", "theme_type");
    if get(&c, "mode").is_empty() {
        let mode = if light_mode_file {
            "light"
        } else {
            match hex6(&get(&c, "background")).filter(|_| get(&c, "background").starts_with('#')) {
                Some((r, g, b)) if r + g + b > 382 => "light",
                _ => "dark",
            }
        };
        c.insert("mode".into(), mode.into());
    }
    let v = get(&c, "mode");
    c.insert("theme_type".into(), v);
    c
}

/// Omarchy's `normalizeColor`: `#rrggbbaa`, `0xAARRGGBB`, `rgb()` and `rgba()` as `#rrggbb`.
/// Anything else is returned as it is.
pub fn normalize(c: &str) -> String {
    let b = c.as_bytes();
    let hexes = |s: &str| s.bytes().all(|x| x.is_ascii_hexdigit());
    if b.len() == 7 && b[0] == b'#' && hexes(&c[1..]) {
        return c.to_string();
    }
    if b.len() == 9 && b[0] == b'#' && hexes(&c[1..]) {
        return c[..7].to_string();
    }
    if b.len() == 10 && c.starts_with("0x") && hexes(&c[2..]) {
        return format!("#{}", &c[4..10]);
    }
    let lower = c.to_ascii_lowercase();
    let inner = lower.strip_prefix("rgba(").or_else(|| lower.strip_prefix("rgb(")).and_then(|s| s.strip_suffix(')'));
    if let Some(inner) = inner {
        if (inner.len() == 6 || inner.len() == 8) && hexes(inner) {
            return format!("#{}", &inner[..6]);
        }
        let parts: Vec<&str> = inner.split(',').map(str::trim).collect();
        let num = |s: &str| !s.is_empty() && s.bytes().all(|x| x.is_ascii_digit());
        let alpha_ok = parts.len() == 3 || (parts.len() == 4 && !parts[3].is_empty() && parts[3].bytes().all(|x| x.is_ascii_digit() || x == b'.'));
        if (parts.len() == 3 || parts.len() == 4) && parts[..3].iter().all(|p| num(p)) && alpha_ok {
            let v = |s: &str| atoi0(s).min(255);
            return format!("#{:02x}{:02x}{:02x}", v(parts[0]), v(parts[1]), v(parts[2]));
        }
    }
    c.to_string()
}

/// The resolved palette of a `colors.toml`, either kind, as the 22 colours Eggentic works with.
/// The terminal colours are `color0` to `color15` as Omarchy fills them in, so a theme written
/// with names only (or only some of them) has them all.
pub fn palette_from_toml(text: &str, light_mode_file: bool) -> Result<Palette, String> {
    let c = resolve(&parse(text), light_mode_file);
    palette_from_resolved(&c)
}

/// The 22 colours from a resolved palette (the output of [`resolve`], or of
/// `omarchy-theme-color --all`).
pub fn palette_from_resolved(c: &HashMap<String, String>) -> Result<Palette, String> {
    let get = |k: &str| -> Result<Rgb, String> {
        let v = c.get(k).map(String::as_str).unwrap_or("");
        if v.is_empty() {
            return Err(match k {
                "background" | "foreground" => format!("colors.toml has no {k} (nor the old color{} it can come from)", if k == "background" { 0 } else { 7 }),
                _ => match SEMANTIC_TO_ANSI.iter().find(|(ansi, _)| *ansi == k) {
                    Some((_, name)) => format!("colors.toml gives no colour for {k} (it has neither {name} nor {k})"),
                    None => format!("colors.toml gives no colour for {k}"),
                },
            });
        }
        parse_hex(&normalize(v)).map(|(rgb, _)| rgb).map_err(|e| format!("colors.toml {k}: {e}"))
    };
    let background = get("background")?;
    let foreground = get("foreground")?;
    let mut colors = [Rgb::new(0, 0, 0); 16];
    for (i, slot) in colors.iter_mut().enumerate() {
        *slot = get(&format!("color{i}"))?;
    }
    Ok(Palette {
        accent: get("accent")?,
        cursor: get("cursor")?,
        foreground,
        background,
        selection_foreground: get("selection_foreground")?,
        selection_background: get("selection_background")?,
        colors,
    })
}
