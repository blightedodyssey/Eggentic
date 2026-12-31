//! An Omarchy theme folder from a wallpaper (Eggentic step 1). Linux only; nothing here is built
//! on Windows.
//!
//! The colours come from the same engine as Waifer's own themes (`extract`, `modes`,
//! `presets`), then go through [`readable`](crate::readable) so every text and terminal colour
//! reads on the background. The folder works on both kinds of Omarchy:
//!
//! - `colors.toml` holds the colours twice: by name (`muted`, `red`, `bright_red` and so on, as
//!   Omarchy quattro's themes have them) and as `color0` to `color15` (Omarchy 3.x). Each Omarchy
//!   renders its terminal, Hyprland, bar and other configs from the keys it knows; quattro gives
//!   the names precedence, and both say the same. See [`omarchy_colors`](crate::omarchy_colors).
//! - `hyprland.lua` (quattro, whose Hyprland settings are Lua) and `hyprland.conf` (3.x): the
//!   border colours and square corners, popped windows included.
//! - the wallpaper in `backgrounds/`, and `preview.png` for the theme picker.
//!
//! Dark only: no `light.mode` is written, and `mode = "dark"` is.
//!
//! Square corners: Omarchy already draws windows, the bar and its popups square; the theme's
//! Hyprland file also squares popped windows (rounded 8 by default), and when Omarchy's
//! screen-share picker template is installed its rendered copy has every radius set to 0.

use std::path::{Path, PathBuf};

use serde_json::Value;
use crate::env::Env;

use crate::color::{mix, parse_hex, Rgb};
use crate::contrast::ratio;
use crate::decode::{decode_file, RgbaImage};
use crate::extract::extract_swatches;
use crate::modes::{theme_from_swatches_mode, Mode, Tuning};
use crate::presets;
use crate::omarchy_colors;
use crate::readable::{faint, readable, sink, TEXT_MIN};

/// Omarchy's template for the screen-share picker, relative to its install folder.
pub const SHARE_PICKER_TEMPLATE: &str = "default/themed/hyprland-preview-share-picker.css.tpl";

/// How the colours are made.
#[derive(Debug, Clone)]
pub struct Options {
    pub mode: Mode,
    /// -1..1, as in the Waifer themer.
    pub vibrance: f64,
    pub contrast: f64,
    /// A built-in preset's colours in place of the wallpaper's (the wallpaper is still the
    /// background). Only dark presets.
    pub preset: Option<String>,
}

impl Default for Options {
    fn default() -> Self {
        Options { mode: Mode::Normal, vibrance: 0.0, contrast: 0.0, preset: None }
    }
}

/// The 22 colours of Omarchy's `colors.toml`, in the order its own themes list them.
#[derive(Debug, Clone, PartialEq)]
pub struct Palette {
    pub accent: Rgb,
    pub cursor: Rgb,
    pub foreground: Rgb,
    pub background: Rgb,
    pub selection_foreground: Rgb,
    pub selection_background: Rgb,
    pub colors: [Rgb; 16],
}

impl Palette {
    /// Key and colour pairs in `colors.toml` order.
    pub fn entries(&self) -> Vec<(String, Rgb)> {
        let mut out = vec![
            ("accent".to_string(), self.accent),
            ("cursor".to_string(), self.cursor),
            ("foreground".to_string(), self.foreground),
            ("background".to_string(), self.background),
            ("selection_foreground".to_string(), self.selection_foreground),
            ("selection_background".to_string(), self.selection_background),
        ];
        out.extend(self.colors.iter().enumerate().map(|(i, c)| (format!("color{i}"), *c)));
        out
    }
}

fn colour(theme: &Value, pointer: &str) -> Result<Rgb, String> {
    let hex = theme.pointer(pointer).and_then(Value::as_str).ok_or_else(|| format!("theme{} is missing", pointer.replace('/', ".")))?;
    parse_hex(hex).map(|(c, _)| c)
}

/// The dark, readable engine theme for an image: the wallpaper's swatches through the chosen
/// mode and sliders, or a preset, then lifted by [`readable`].
pub fn theme_for(img: &RgbaImage, opts: &Options) -> Result<Value, String> {
    let raw = match &opts.preset {
        Some(name) => presets::preset(name)?,
        None => {
            let sw = extract_swatches(img.width, img.height, &img.rgba, 8);
            let tuning = Tuning { dark: true, vibrance: opts.vibrance, contrast: opts.contrast };
            theme_from_swatches_mode(&sw, opts.mode, tuning)?
        }
    };
    if raw.get("dark").and_then(Value::as_bool) != Some(true) {
        return Err(format!("{} is a light theme; only dark themes are written", raw["name"].as_str().unwrap_or("this preset")));
    }
    readable(&raw)
}

/// Maps an engine theme onto Omarchy's keys. The selection background is the accent mixed into
/// the background, darkened until the selected text reads on it.
pub fn palette(theme: &Value) -> Result<Palette, String> {
    let bg = colour(theme, "/semantic/bg_base")?;
    let fg = colour(theme, "/semantic/fg_primary")?;
    let accent = colour(theme, "/semantic/accent_primary")?;
    let mut colors = [Rgb::new(0, 0, 0); 16];
    for (i, c) in colors.iter_mut().enumerate() {
        *c = colour(theme, &format!("/ansi/{i}"))?;
    }
    let selection_background = sink(mix(bg, accent, 0.35), fg, TEXT_MIN);
    Ok(Palette { accent, cursor: fg, foreground: fg, background: bg, selection_foreground: fg, selection_background, colors })
}

/// The ANSI number behind each of quattro's colour names, in the order its themes list them.
const NAMED: [(&str, usize); 12] = [
    ("red", 1),
    ("green", 2),
    ("yellow", 3),
    ("blue", 4),
    ("magenta", 5),
    ("cyan", 6),
    ("bright_red", 9),
    ("bright_green", 10),
    ("bright_yellow", 11),
    ("bright_blue", 12),
    ("bright_magenta", 13),
    ("bright_cyan", 14),
];

/// `colors.toml` for both kinds of Omarchy. First the names quattro's themes use, which it reads
/// ahead of the old keys: `muted` is colour 8, `selection` the selection background and
/// `bright_foreground` the cursor (quattro takes its cursor and selected text from it), and the
/// twelve hues are colours 1-6 and 9-14. Then the 22 keys of Omarchy 3.x, the same colours again.
/// Quattro's own resolver ([`omarchy_colors::palette_from_toml`]) reads this back as the same
/// palette, but for colours 0 and 7: Omarchy always shows the background and foreground there.
pub fn colors_toml(p: &Palette) -> String {
    let mut out = String::from("mode = \"dark\"\n\n");
    let line = |out: &mut String, k: &str, c: Rgb| out.push_str(&format!("{k} = \"{}\"\n", c.hex()));
    line(&mut out, "accent", p.accent);
    line(&mut out, "selection", p.selection_background);
    line(&mut out, "muted", p.colors[8]);
    out.push('\n');
    line(&mut out, "background", p.background);
    line(&mut out, "foreground", p.foreground);
    line(&mut out, "bright_foreground", p.cursor);
    out.push('\n');
    for (i, (k, n)) in NAMED.iter().enumerate() {
        if i == 6 {
            out.push('\n');
        }
        line(&mut out, k, p.colors[*n]);
    }
    out.push_str("\n# The same colours for Omarchy 3.x.\n");
    for (i, (k, c)) in p.entries().iter().enumerate() {
        if i == 6 {
            out.push('\n');
        }
        line(&mut out, k, *c);
    }
    out
}

/// The palette quattro shows for `p` once written: colour 0 is the background and colour 7 the
/// foreground, whatever the theme says (Omarchy's `resolveColors`).
pub fn as_omarchy_shows(p: &Palette) -> Palette {
    let mut q = p.clone();
    q.colors[0] = p.background;
    q.colors[7] = p.foreground;
    q
}

/// The theme's `hyprland.lua`, for Omarchy quattro, which loads it after its own settings. Like
/// `hyprland.conf` it takes the place of the file Omarchy renders from its template
/// (`default/themed/hyprland.lua.tpl`), so it keeps that template's border colours (the accent,
/// and its default grey for inactive windows) and adds the square corners.
pub fn hyprland_lua(p: &Palette) -> String {
    format!(
        "-- Written by eggentic-theme. Omarchy quattro loads this after its own settings.\n\
         local active_border_color = \"{}\"\n\
         local inactive_border_color = \"rgba(595959aa)\"\n\n\
         hl.config({{\n\
         \x20 general = {{\n    col = {{\n      active_border = active_border_color,\n      inactive_border = inactive_border_color,\n    }},\n  }},\n\n\
         \x20 group = {{\n    col = {{\n      border_active = active_border_color,\n      border_inactive = inactive_border_color,\n    }},\n  }},\n\n\
         \x20 -- Square corners everywhere.\n\
         \x20 decoration = {{\n    rounding = 0,\n  }},\n\
         }})\n\n\
         -- Popped windows too (Omarchy rounds those by 8).\n\
         o.window({{ tag = \"pop\" }}, {{ rounding = 0 }})\n",
        p.accent.hex()
    )
}

/// The theme's `hyprland.conf`. A theme that ships one replaces the one Omarchy renders from its
/// template, so this keeps the template's border colours and adds the square corners.
pub fn hyprland_conf(p: &Palette) -> String {
    let a = &p.accent.hex()[1..];
    format!(
        "$activeBorderColor = rgb({a})\n\ngeneral {{\n    col.active_border = $activeBorderColor\n}}\n\ngroup {{\n    col.border_active = $activeBorderColor\n}}\n\n\
         # Square corners everywhere, popped windows included (Omarchy rounds those by 8).\n\
         decoration {{\n    rounding = 0\n}}\nwindowrule = rounding 0, match:tag pop\n"
    )
}

/// Fills an Omarchy template as `omarchy-theme-set-templates` does, from the whole palette
/// Omarchy would resolve from this theme's `colors.toml` (`{{ key }}`, `{{ key_strip }}` without
/// the `#`, `{{ key_rgb }}` as `r,g,b`, and `{{ mix a b 15% }}`), then sets every CSS
/// `border-radius` to 0. A placeholder it can't fill is an error, so a template that needs more
/// than this is left to Omarchy.
pub fn render_template(tpl: &str, p: &Palette) -> Result<String, String> {
    let colors = omarchy_colors::resolve(&omarchy_colors::parse(&colors_toml(p)), false);
    let mut out = String::with_capacity(tpl.len());
    for (i, line) in tpl.split('\n').enumerate() {
        if i > 0 {
            out.push('\n');
        }
        out.push_str(&render_line(line, &colors)?);
    }
    Ok(square_corners(&out))
}

fn rgb_string(hex: &str) -> Option<String> {
    parse_hex(hex).ok().filter(|_| hex.len() == 7).map(|(c, _)| format!("{},{},{}", c.r, c.g, c.b))
}

fn token_value(token: &str, colors: &std::collections::HashMap<String, String>) -> Option<String> {
    let inner = token.strip_prefix("{{ ")?.strip_suffix(" }}")?;
    if let Some(v) = colors.get(inner) {
        return Some(v.clone());
    }
    if let Some(k) = inner.strip_suffix("_strip") {
        if let Some(v) = colors.get(k) {
            return Some(v.trim_start_matches('#').to_string());
        }
    }
    if let Some(k) = inner.strip_suffix("_rgb") {
        if let Some(v) = colors.get(k) {
            return rgb_string(v);
        }
    }
    let words: Vec<&str> = inner.split_whitespace().collect();
    if let ["mix" | "mix_strip" | "mix_rgb", a, b, amount] = words.as_slice() {
        let (a, b) = (parse_hex(colors.get(*a)?).ok()?.0, parse_hex(colors.get(*b)?).ok()?.0);
        let t = match amount.strip_suffix('%') {
            Some(n) => n.parse::<f64>().ok()? / 100.0,
            None => {
                let n = amount.parse::<f64>().ok()?;
                if n > 1.0 { n / 100.0 } else { n }
            }
        }
        .clamp(0.0, 1.0);
        let m = |x: u8, y: u8| (x as f64 * (1.0 - t) + y as f64 * t + 0.5) as u8;
        let hex = Rgb::new(m(a.r, b.r), m(a.g, b.g), m(a.b, b.b)).hex();
        return match words[0] {
            "mix" => Some(hex),
            "mix_strip" => Some(hex[1..].to_string()),
            _ => rgb_string(&hex),
        };
    }
    None
}

fn render_line(line: &str, colors: &std::collections::HashMap<String, String>) -> Result<String, String> {
    let mut out = String::with_capacity(line.len());
    let mut rest = line;
    while let Some(open) = rest.find("{{") {
        let Some(span) = rest[open + 2..].find("}}") else { break };
        let token = &rest[open..open + 2 + span + 2];
        match token_value(token, colors) {
            Some(v) => {
                out.push_str(&rest[..open]);
                out.push_str(&v);
                rest = &rest[open + token.len()..];
            }
            None => return Err(format!("the template has {token}, which this can't fill")),
        }
    }
    out.push_str(rest);
    Ok(out)
}

/// Every `border-radius: ...;` in a stylesheet becomes `border-radius: 0;`.
pub fn square_corners(css: &str) -> String {
    let mut out = String::with_capacity(css.len());
    let mut rest = css;
    while let Some(i) = rest.find("border-radius:") {
        out.push_str(&rest[..i]);
        out.push_str("border-radius: 0;");
        rest = &rest[i..];
        rest = match rest.find(';') {
            Some(j) => &rest[j + 1..],
            None => "",
        };
    }
    out.push_str(rest);
    out
}

/// Where Omarchy's share-picker template is: `$OMARCHY_PATH`, then `~/.local/share/omarchy`.
pub fn find_share_picker_template(env: &Env) -> Option<PathBuf> {
    let roots = [env.omarchy_path.clone(), env.home.as_ref().map(|h| h.join(".local/share/omarchy"))];
    roots.into_iter().flatten().map(|r| r.join(SHARE_PICKER_TEMPLATE)).find(|p| p.is_file())
}

/// The theme picker's preview: the wallpaper cropped to fill 1800 x 1012 (the size of Omarchy's
/// own previews), with a band along the bottom showing background, foreground, accent and the 16
/// terminal colours as square tiles.
pub fn preview(img: &RgbaImage, p: &Palette) -> Result<image::RgbaImage, String> {
    const W: u32 = 1800;
    const H: u32 = 1012;
    const BAND: u32 = 150;
    let src = image::RgbaImage::from_raw(img.width, img.height, img.rgba.clone()).ok_or("the decoded image has the wrong size")?;
    let mut out = image::DynamicImage::ImageRgba8(src).resize_to_fill(W, H, image::imageops::FilterType::Triangle).to_rgba8();
    let px = |c: Rgb| image::Rgba([c.r, c.g, c.b, 255]);
    let fill = |out: &mut image::RgbaImage, x0: u32, y0: u32, w: u32, h: u32, c: Rgb| {
        for y in y0..(y0 + h).min(H) {
            for x in x0..(x0 + w).min(W) {
                out.put_pixel(x, y, px(c));
            }
        }
    };
    fill(&mut out, 0, H - BAND, W, BAND, p.background);
    let tiles: Vec<Rgb> = [p.background, p.foreground, p.accent].into_iter().chain(p.colors).collect();
    let (pad, gap) = (24u32, 8u32);
    let n = tiles.len() as u32;
    let tile = (W - 2 * pad - gap * (n - 1)) / n;
    let y0 = H - BAND + (BAND - tile) / 2;
    for (i, c) in tiles.iter().enumerate() {
        let x0 = pad + i as u32 * (tile + gap);
        fill(&mut out, x0, y0, tile, tile, p.foreground); // a 2 px frame so the background tile shows
        fill(&mut out, x0 + 2, y0 + 2, tile - 4, tile - 4, *c);
    }
    Ok(out)
}

/// What [`write`] did.
#[derive(Debug, Clone, PartialEq)]
pub struct Written {
    pub dir: PathBuf,
    pub files: Vec<PathBuf>,
    pub palette: Palette,
    /// Lowest contrast on the background among the text colours (foreground, accent, colour 1-7
    /// and 9-15), and colour 8's.
    pub lowest_text: f64,
    pub color8: f64,
    /// Things left out, such as the share picker when Omarchy's template is not installed.
    pub notes: Vec<String>,
}

/// Writes the theme folder for `wallpaper` into `dir`. An existing non-empty folder is refused
/// unless `force`, which overwrites the files this writes and leaves the others.
pub fn write(wallpaper: &Path, dir: &Path, opts: &Options, force: bool, share_picker: Option<&Path>) -> Result<Written, String> {
    if is_drive_path(dir) {
        return Err(format!("{} is a Windows drive path; give a folder on this computer", dir.display()));
    }
    if !force && dir.read_dir().map(|mut d| d.next().is_some()).unwrap_or(false) {
        return Err(format!("{} already exists and is not empty (use --force to overwrite)", dir.display()));
    }
    let img = decode_file(wallpaper).map_err(|e| format!("{}: {e}", wallpaper.display()))?;
    let theme = theme_for(&img, opts)?;
    let left = faint(&theme)?;
    if !left.is_empty() {
        return Err(format!("colours still too faint after the readability pass: {left:?}"));
    }
    let pal = palette(&theme)?;
    let io = |p: &Path, e: std::io::Error| format!("{}: {e}", p.display());
    let bg_dir = dir.join("backgrounds");
    std::fs::create_dir_all(&bg_dir).map_err(|e| io(&bg_dir, e))?;
    let mut files = Vec::new();
    let mut put = |name: &str, text: String| -> Result<(), String> {
        let p = dir.join(name);
        std::fs::write(&p, text).map_err(|e| io(&p, e))?;
        files.push(p);
        Ok(())
    };
    put("colors.toml", colors_toml(&pal))?;
    put("hyprland.lua", hyprland_lua(&pal))?;
    put("hyprland.conf", hyprland_conf(&pal))?;
    let mut notes = Vec::new();
    match share_picker {
        Some(tpl) => {
            let text = std::fs::read_to_string(tpl).map_err(|e| io(tpl, e))?;
            match render_template(&text, &pal) {
                Ok(css) => put("hyprland-preview-share-picker.css", css)?,
                Err(e) => notes.push(format!("Omarchy's {SHARE_PICKER_TEMPLATE} was left to Omarchy ({e}), so the screen-share picker keeps its own corners")),
            }
        }
        None => notes.push(format!("Omarchy's {SHARE_PICKER_TEMPLATE} was not found, so the screen-share picker keeps its 5 px corners")),
    }
    let name = wallpaper.file_name().ok_or_else(|| format!("{} has no file name", wallpaper.display()))?;
    let bg_file = bg_dir.join(name);
    std::fs::copy(wallpaper, &bg_file).map_err(|e| io(&bg_file, e))?;
    files.push(bg_file);
    let prev = dir.join("preview.png");
    preview(&img, &pal)?.save(&prev).map_err(|e| format!("{}: {e}", prev.display()))?;
    files.push(prev);

    let on_bg = |c: Rgb| ratio(c, pal.background);
    let text = [pal.foreground, pal.accent].into_iter().chain([1, 2, 3, 4, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15].map(|i| pal.colors[i]));
    let lowest_text = text.map(on_bg).fold(f64::INFINITY, f64::min);
    Ok(Written { dir: dir.to_path_buf(), files, color8: on_bg(pal.colors[8]), palette: pal, lowest_text, notes })
}

/// True for a Windows drive path such as `C:\\x` or `C:/x`. On Linux that is a folder named
/// `C:\\x` in the current folder, which is never what was meant.
pub fn is_drive_path(p: &Path) -> bool {
    let b = p.as_os_str().as_encoded_bytes();
    b.len() >= 3 && b[0].is_ascii_alphabetic() && b[1] == b':' && (b[2] == b'\\' || b[2] == b'/')
}

/// A theme folder name from a wallpaper's file name: lower case, words joined by dashes.
pub fn slug(path: &Path) -> String {
    let stem = path.file_stem().map(|s| s.to_string_lossy().to_lowercase()).unwrap_or_default();
    let mut out = String::new();
    for ch in stem.chars() {
        if ch.is_ascii_alphanumeric() {
            out.push(ch);
        } else if !out.ends_with('-') && !out.is_empty() {
            out.push('-');
        }
    }
    let out = out.trim_end_matches('-').to_string();
    if out.is_empty() { "wallpaper".into() } else { out }
}

#[cfg(test)]
#[path = "omarchy_tests.rs"]
mod tests;
