//! An Omarchy theme folder from a wallpaper (Eggentic step 1). Linux only; nothing here is built
//! on Windows.
//!
//! The colours come from the same engine as Waifer's own themes (`extract`, `modes`,
//! `presets`), then go through [`readable`](crate::readable) so every text and terminal colour
//! reads on the background. The folder follows Omarchy 3.8's theme layout: `colors.toml` (which
//! `omarchy-theme-set-templates` turns into the Ghostty, Alacritty, Kitty, btop, Hyprland, Mako,
//! Walker, Waybar and other configs), the wallpaper in `backgrounds/`, and `preview.png` for the
//! theme picker. Dark only: no `light.mode` is written.
//!
//! Square corners: Omarchy already draws Hyprland windows, Waybar, Mako, SwayOSD and Hyprlock
//! square; the theme's `hyprland.conf` also squares popped windows (rounded 8 by default), and
//! when Omarchy's screen-share picker template is installed its rendered copy has every radius set
//! to 0.

use std::path::{Path, PathBuf};

use serde_json::Value;
use crate::env::Env;

use crate::color::{mix, parse_hex, Rgb};
use crate::contrast::ratio;
use crate::decode::{decode_file, RgbaImage};
use crate::extract::extract_swatches;
use crate::modes::{theme_from_swatches_mode, Mode, Tuning};
use crate::presets;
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

/// `colors.toml` as Omarchy's themes write it.
pub fn colors_toml(p: &Palette) -> String {
    let mut out = String::new();
    for (i, (k, c)) in p.entries().iter().enumerate() {
        if i == 6 {
            out.push('\n');
        }
        out.push_str(&format!("{k} = \"{}\"\n", c.hex()));
    }
    out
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

/// Fills an Omarchy template as `omarchy-theme-set-templates` does (`{{ key }}`,
/// `{{ key_strip }}` without the `#`, `{{ key_rgb }}` as `r,g,b`), then sets every CSS
/// `border-radius` to 0.
pub fn render_template(tpl: &str, p: &Palette) -> String {
    let mut s = tpl.to_string();
    for (k, c) in p.entries() {
        let hex = c.hex();
        s = s.replace(&format!("{{{{ {k} }}}}"), &hex);
        s = s.replace(&format!("{{{{ {k}_strip }}}}"), &hex[1..]);
        s = s.replace(&format!("{{{{ {k}_rgb }}}}"), &format!("{},{},{}", c.r, c.g, c.b));
    }
    square_corners(&s)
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
    put("hyprland.conf", hyprland_conf(&pal))?;
    let mut notes = Vec::new();
    match share_picker {
        Some(tpl) => {
            let text = std::fs::read_to_string(tpl).map_err(|e| io(tpl, e))?;
            put("hyprland-preview-share-picker.css", render_template(&text, &pal))?;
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
