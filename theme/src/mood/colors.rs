//! A mood's colours: the current theme's own colours, reshaped by the mood's four colour values,
//! then put through the same readability rules as the wallpaper command
//! ([`readable`](crate::readable)). Nothing new is invented: every hue comes from the theme.

use serde_json::{json, Value};

use crate::color::{from_hsl, parse_hex, Rgb};
use crate::contrast::ratio;
use crate::omarchy::Palette;
use crate::readable::{faint, lift, readable, sink, DIM_MIN, TEXT_ANSI, TEXT_MIN};

use super::values::Colors;

const KEYS: [&str; 6] = ["accent", "cursor", "foreground", "background", "selection_foreground", "selection_background"];

/// The 22 colours of an Omarchy `colors.toml`. Other lines are not needed here.
pub fn parse_colors_toml(text: &str) -> Result<Palette, String> {
    let mut found: std::collections::HashMap<String, Rgb> = std::collections::HashMap::new();
    for line in text.lines() {
        let Some((k, v)) = line.split_once('=') else { continue };
        let (k, v) = (k.trim(), v.trim().trim_matches('"').trim_matches('\''));
        if KEYS.contains(&k) || k.strip_prefix("color").and_then(|n| n.parse::<usize>().ok()).is_some_and(|n| n < 16) {
            found.insert(k.to_string(), parse_hex(v).map_err(|e| format!("colors.toml {k}: {e}"))?.0);
        }
    }
    let get = |k: &str| found.get(k).copied().ok_or_else(|| format!("colors.toml has no {k}"));
    let mut colors = [Rgb::new(0, 0, 0); 16];
    for (i, c) in colors.iter_mut().enumerate() {
        *c = get(&format!("color{i}"))?;
    }
    let foreground = get("foreground")?;
    Ok(Palette {
        accent: get("accent")?,
        cursor: found.get("cursor").copied().unwrap_or(foreground),
        foreground,
        background: get("background")?,
        selection_foreground: found.get("selection_foreground").copied().unwrap_or(foreground),
        selection_background: get("selection_background")?,
        colors,
    })
}

fn saturate(s: f64, by: f64) -> f64 {
    (s * (1.0 + by)).clamp(0.0, 1.0)
}

/// A colour moved with the background: same hue, its saturation scaled, its lightness shifted by
/// the same amount as the background's.
fn with_background(c: Rgb, shift: f64, sat: f64) -> Rgb {
    let (h, s, l) = c.hsl();
    from_hsl(h, saturate(s, sat), (l + shift).clamp(0.0, 1.0))
}

/// A text colour: its distance in lightness from the old background is stretched by `contrast`
/// (`reach` says how far: the body text more than the coloured text, so the colours keep their
/// own lightness apart), measured from the new background, and kept under `max`. With more
/// contrast it is then lifted (under `max`) until it stands out from the new background at least
/// as much more as `contrast` asks, compared with how it stood out in the theme.
fn text(c: Rgb, old: Rgb, new: Rgb, k: &Colors, reach: f64) -> Rgb {
    let (h, s, l) = c.hsl();
    let (old_l, new_l) = (old.hsl().2, new.hsl().2);
    let l = (new_l + (l - old_l) * (1.0 + reach * k.contrast)).clamp(0.0, k.text_lightness_max);
    let mut out = from_hsl(h, saturate(s, 0.6 * k.saturation), l);
    if k.contrast > 0.0 {
        let want = ratio(c, old) * (1.0 + 0.25 * k.contrast);
        let (h, s, mut l) = out.hsl();
        while ratio(out, new) < want && l + 0.01 <= k.text_lightness_max {
            l += 0.01;
            out = from_hsl(h, s, l);
        }
    }
    out
}

/// The palette for a mood, built from `base` (the current theme's colours).
pub fn reshape(base: &Palette, k: &Colors) -> Result<Palette, String> {
    let (h, s, old_l) = base.background.hsl();
    let bg = from_hsl(h, saturate(s, 0.5 * k.saturation), k.background_lightness);
    let shift = bg.hsl().2 - old_l;
    let t = |c: Rgb| text(c, base.background, bg, k, 0.4);
    let tc = |c: Rgb| text(c, base.background, bg, k, 0.2);
    let mut colors = base.colors;
    colors[0] = with_background(base.colors[0], shift, 0.5 * k.saturation);
    for i in 1..16 {
        colors[i] = if i == 7 || i == 15 { t(base.colors[i]) } else { tc(base.colors[i]) };
    }
    // The same readability rules as the wallpaper command, on the engine's own shape of a theme.
    let engine = json!({
        "dark": true,
        "semantic": { "bg_base": bg.hex(), "fg_primary": t(base.foreground).hex(), "accent_primary": tc(base.accent).hex(), "accent_secondary": tc(base.accent).hex() },
        "ansi": colors.iter().map(|c| c.hex()).collect::<Vec<_>>(),
    });
    let fixed = readable(&engine)?;
    let left = faint(&fixed)?;
    if !left.is_empty() {
        return Err(format!("colours still too faint after the readability pass: {left:?}"));
    }
    let hex = |v: &Value| parse_hex(v.as_str().unwrap_or("")).map(|(c, _)| c);
    let foreground = hex(&fixed["semantic"]["fg_primary"])?;
    for (i, c) in colors.iter_mut().enumerate() {
        *c = hex(&fixed["ansi"][i])?;
    }
    let selection_foreground = lift(t(base.selection_foreground), bg, TEXT_MIN);
    let selection_background = sink(with_background(base.selection_background, shift, 0.5 * k.saturation), selection_foreground, TEXT_MIN);
    Ok(Palette {
        accent: hex(&fixed["semantic"]["accent_primary"])?,
        cursor: lift(t(base.cursor), bg, TEXT_MIN),
        foreground,
        background: bg,
        selection_foreground,
        selection_background,
        colors,
    })
}

/// One line of the readability report.
#[derive(Debug, Clone, PartialEq)]
pub struct Check {
    pub what: String,
    pub value: f64,
    pub min: f64,
}

impl Check {
    pub fn pass(&self) -> bool {
        self.value >= self.min
    }
}

/// Every contrast the wallpaper command holds a theme to, on this palette: foreground, cursor,
/// accent and colours 1-7 and 9-15 at 4.5:1, colour 8 at 3:1, and the selected text on the
/// selection at 4.5:1.
pub fn checks(p: &Palette) -> Vec<Check> {
    let on_bg = |what: &str, c: Rgb, min: f64| Check { what: what.to_string(), value: ratio(c, p.background), min };
    let mut out = vec![on_bg("foreground", p.foreground, TEXT_MIN), on_bg("cursor", p.cursor, TEXT_MIN), on_bg("accent", p.accent, TEXT_MIN)];
    out.extend(TEXT_ANSI.iter().map(|&i| on_bg(&format!("color{i}"), p.colors[i], TEXT_MIN)));
    out.push(on_bg("color8", p.colors[8], DIM_MIN));
    out.push(Check { what: "selection".into(), value: ratio(p.selection_foreground, p.selection_background), min: TEXT_MIN });
    out
}

/// The text colours that readability had to lift past the mood's lightest allowed text.
pub fn over_cap(p: &Palette, k: &Colors) -> Vec<String> {
    let mut texts = vec![("foreground".to_string(), p.foreground), ("accent".to_string(), p.accent)];
    texts.extend((1..16).map(|i| (format!("color{i}"), p.colors[i])));
    texts.into_iter().filter(|(_, c)| c.hsl().2 > k.text_lightness_max + 0.005).map(|(n, _)| n).collect()
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::omarchy::colors_toml;
    use crate::presets;

    fn base(name: &str) -> Palette {
        crate::omarchy::palette(&readable(&presets::preset(name).unwrap()).unwrap()).unwrap()
    }

    fn k(sat: f64, con: f64, bg: f64, max: f64) -> Colors {
        Colors { saturation: sat, contrast: con, background_lightness: bg, text_lightness_max: max }
    }

    #[test]
    fn colors_toml_reads_back_what_the_theme_command_writes() {
        let p = base("Nord");
        assert_eq!(parse_colors_toml(&colors_toml(&p)).unwrap(), p);
        assert!(parse_colors_toml("background = \"#000000\"").unwrap_err().contains("no color0"));
    }

    #[test]
    fn every_mood_corner_on_every_dark_preset_reads_well() {
        let mut dark = 0;
        for name in presets::names() {
            let raw = presets::preset(name).unwrap();
            if raw["dark"].as_bool() != Some(true) {
                continue;
            }
            dark += 1;
            let b = crate::omarchy::palette(&readable(&raw).unwrap()).unwrap();
            for sat in [-1.0, 0.0, 1.0] {
                for con in [-1.0, 0.0, 1.0] {
                    for bg in [0.04, 0.16, 0.30] {
                        for max in [0.70, 0.97] {
                            let p = reshape(&b, &k(sat, con, bg, max)).unwrap();
                            let bad: Vec<_> = checks(&p).into_iter().filter(|c| !c.pass()).collect();
                            assert!(bad.is_empty(), "{name} {sat} {con} {bg} {max}: {bad:?}");
                            assert!((p.background.hsl().2 - bg).abs() < 0.01, "{name}: background lightness kept");
                        }
                    }
                }
            }
        }
        assert!(dark >= 10, "{dark} dark presets");
    }

    #[test]
    fn hues_come_from_the_theme() {
        let b = base("Tokyo Night");
        let p = reshape(&b, &k(0.3, 0.5, 0.16, 0.86)).unwrap();
        for i in [1, 2, 4, 5] {
            let (h0, s0, _) = b.colors[i].hsl();
            let (h1, _, _) = p.colors[i].hsl();
            if s0 > 0.1 {
                assert!(crate::color::hue_delta(h0, h1) < 6.0, "color{i}: {h0} -> {h1}");
            }
        }
    }

    #[test]
    fn more_contrast_means_more_room_between_text_and_background() {
        let b = base("Catppuccin");
        let soft = reshape(&b, &k(0.0, -1.0, 0.16, 0.97)).unwrap();
        let hard = reshape(&b, &k(0.0, 1.0, 0.16, 0.97)).unwrap();
        assert!(ratio(hard.foreground, hard.background) > ratio(soft.foreground, soft.background));
    }
}
