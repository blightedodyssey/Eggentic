//! A skin's pack: `manifest.json` with the drawings (`eggentic-art/1`, see `art/FORMAT.md`) and
//! `skin.json` with where the colours go, the font and the bubbles' words (`eggentic-skin/1`).
//!
//! The loader is strict. A pack can come from anywhere, so a link, a way out of the folder, a big
//! file, a wrong size, an unknown colour: the pack is refused with one clear sentence.

use std::collections::BTreeMap;
use std::path::{Path, PathBuf};

use serde_json::Value;

use crate::color::{parse_hex, Rgb};

pub const ART_FORMAT: &str = "eggentic-art/1";
pub const SKIN_FORMAT: &str = "eggentic-skin/1";
pub const STATES: [&str; 5] = ["working", "waiting", "done", "stuck", "asleep"];
/// The colours every skin has under these names.
pub const SLOTS: [&str; 10] = ["ink", "paper", "panel", "panel_edge", "muted", "needs", "needs_ink", "done", "stuck", "asleep"];
pub const ROOM: (u32, u32) = (640, 360);
/// The side of a creature's cell and of the card's frame, and the frame's corners.
pub const CELL: u32 = 24;
pub const CORNER: u32 = 8;
const MAX_FILE: u64 = 1 << 20;
const MAX_FILES: usize = 256;
const CLEAR: u16 = u16::MAX;

/// A drawing: for each pixel the number of its colour in the pack's palette, or nothing.
#[derive(Debug, Clone, PartialEq)]
pub struct Art {
    pub width: u32,
    pub height: u32,
    pixels: Vec<u16>,
}

impl Art {
    pub fn at(&self, x: u32, y: u32) -> Option<usize> {
        let p = self.pixels[(y * self.width + x) as usize];
        (p != CLEAR).then_some(p as usize)
    }
}

/// A colour in `skin.json`: a name from the palette, or one of its own.
#[derive(Debug, Clone, Copy, PartialEq)]
pub enum Paint {
    Slot(usize),
    Own(Rgb),
}

#[derive(Debug, Clone)]
pub struct Terminal {
    pub screen: Paint,
    pub text: Paint,
    pub accent: Paint,
    pub muted: Paint,
    /// red, green, blue, magenta, cyan. Yellow is always `needs`.
    pub hues: [Paint; 5],
}

#[derive(Debug, Clone)]
pub struct Font {
    pub file: String,
    pub license: String,
    pub family: String,
    pub size: u32,
}

/// The window in the room at one time of the day.
#[derive(Debug, Clone)]
pub struct Sky {
    pub time: String,
    pub art: Art,
    pub at: (u32, u32),
}

#[derive(Debug, Clone)]
pub struct Pack {
    pub dir: PathBuf,
    pub name: String,
    pub title: String,
    pub slots: Vec<(String, Rgb)>,
    pub bar: Paint,
    pub bar_text: Paint,
    pub panel: Paint,
    pub panel_text: Paint,
    pub terminal: Terminal,
    /// The window's frame, from the outside in, and the same for a window without the keyboard.
    pub frame: [Paint; 3],
    pub frame_quiet: [Paint; 3],
    /// The title strip, from the top down.
    pub strip: [Paint; 9],
    pub strip_quiet: [Paint; 9],
    pub font: Font,
    pub lines: BTreeMap<String, Vec<String>>,
    /// What one creature says instead, by its name and state. It may lack any of them.
    pub creature_lines: BTreeMap<String, BTreeMap<String, Vec<String>>>,
    /// How many rows at the top of an `asleep` drawing hold only the letters. 0: they are not apart.
    pub sleep_rows: u32,
    pub wallpaper: Art,
    pub skies: Vec<Sky>,
    pub card: Art,
    pub card_needs: Art,
    /// Every creature's drawing for each state, with its file in the pack.
    pub creatures: BTreeMap<String, BTreeMap<String, (String, Art)>>,
    /// Every file the skin needs, and nothing else that lies in the folder.
    pub files: Vec<String>,
}

impl Pack {
    pub fn slot(&self, name: &str) -> Rgb {
        self.slots[self.number(name).unwrap_or(0)].1
    }

    pub fn number(&self, name: &str) -> Option<usize> {
        self.slots.iter().position(|(n, _)| n == name)
    }
}

/// A pack's or a mode's name: small letters, digits and dashes.
pub fn is_name(s: &str) -> bool {
    (1..=32).contains(&s.len()) && s.starts_with(|c: char| c.is_ascii_lowercase()) && s.chars().all(|c| c.is_ascii_lowercase() || c.is_ascii_digit() || c == '-')
}

/// A file inside the pack: plain names, no way out.
fn is_file_name(s: &str) -> bool {
    s.len() <= 100
        && s.split('/').count() <= 3
        && s.split('/').all(|p| !p.is_empty() && !p.starts_with('.') && p.chars().all(|c| c.is_ascii_alphanumeric() || "-_.".contains(c)))
}

struct Reader<'a> {
    dir: &'a Path,
    slots: Vec<(String, Rgb)>,
    files: Vec<String>,
}

impl Reader<'_> {
    /// The file's bytes. No part of its path in the pack may be a link.
    fn bytes(&mut self, file: &str) -> Result<Vec<u8>, String> {
        if !is_file_name(file) {
            return Err(format!("{file:?} is not a plain file name inside the pack"));
        }
        let mut at = self.dir.to_path_buf();
        for part in file.split('/') {
            at.push(part);
            let m = std::fs::symlink_metadata(&at).map_err(|_| format!("{file} is missing"))?;
            if m.file_type().is_symlink() {
                return Err(format!("{file} is a link, and a pack may only hold real files"));
            }
        }
        let m = std::fs::metadata(&at).map_err(|e| format!("{file}: {e}"))?;
        if !m.is_file() {
            return Err(format!("{file} is not a file"));
        }
        if m.len() > MAX_FILE {
            return Err(format!("{file} is over 1 MB"));
        }
        if !self.files.iter().any(|f| f == file) {
            self.files.push(file.to_string());
        }
        if self.files.len() > MAX_FILES {
            return Err(format!("the pack has over {MAX_FILES} files"));
        }
        std::fs::read(&at).map_err(|e| format!("{file}: {e}"))
    }

    fn json(&mut self, file: &str, format: &str) -> Result<Value, String> {
        let v: Value = serde_json::from_slice(&self.bytes(file)?).map_err(|e| format!("{file} is not good JSON: {e}"))?;
        match v["format"].as_str() {
            Some(f) if f == format => Ok(v),
            f => Err(format!("{file} has the format {:?}, and I read {format}", f.unwrap_or("none"))),
        }
    }

    fn art(&mut self, file: &str, size: Option<(u32, u32)>) -> Result<Art, String> {
        let bytes = self.bytes(file)?;
        let mut reader = image::ImageReader::with_format(std::io::Cursor::new(bytes), image::ImageFormat::Png);
        let mut limits = image::Limits::default();
        (limits.max_image_width, limits.max_image_height) = (Some(1024), Some(1024));
        reader.limits(limits);
        let img = reader.decode().map_err(|e| format!("{file} is not a PNG I can read: {e}"))?.to_rgba8();
        let (width, height) = img.dimensions();
        if let Some((w, h)) = size.filter(|s| *s != (width, height)) {
            return Err(format!("{file} is {width} by {height}, and has to be {w} by {h}"));
        }
        let mut pixels = Vec::with_capacity((width * height) as usize);
        for (x, y, p) in img.enumerate_pixels() {
            let [r, g, b, a] = p.0;
            pixels.push(match a {
                0 => CLEAR,
                255 => match self.slots.iter().position(|(_, c)| *c == Rgb::new(r, g, b)) {
                    Some(i) => i as u16,
                    None => return Err(format!("{file} has the colour {} at {x}, {y}, which is not in the palette", Rgb::new(r, g, b).hex())),
                },
                _ => return Err(format!("{file} is half see-through at {x}, {y}: a pixel is there or it isn't")),
            });
        }
        Ok(Art { width, height, pixels })
    }

    fn paint(&self, v: &Value, what: &str) -> Result<Paint, String> {
        let s = v.as_str().ok_or_else(|| format!("skin.json names no colour for {what}"))?;
        if s.starts_with('#') {
            return Ok(Paint::Own(full_hex(s).ok_or_else(|| format!("skin.json: {s:?} for {what} is not a colour like #a1b2c3"))?));
        }
        self.slots.iter().position(|(n, _)| n == s).map(Paint::Slot).ok_or_else(|| format!("skin.json: {what} has the colour {s:?}, which is not in the palette"))
    }

    fn paints<const N: usize>(&self, v: &Value, what: &str) -> Result<[Paint; N], String> {
        let list = v.as_array().filter(|l| l.len() == N).ok_or_else(|| format!("skin.json: {what} needs {N} colours"))?;
        let all = list.iter().map(|c| self.paint(c, what)).collect::<Result<Vec<_>, _>>()?;
        all.try_into().map_err(|_| format!("skin.json: {what} needs {N} colours"))
    }
}

fn full_hex(s: &str) -> Option<Rgb> {
    parse_hex(s).ok().filter(|_| s.len() == 7).map(|(c, _)| c)
}

/// Words a person sees: short, one line, nothing that could be taken for markup.
fn words(v: &Value, what: &str, max: usize) -> Result<String, String> {
    let s = v.as_str().unwrap_or("").trim();
    if s.is_empty() || s.chars().count() > max || s.chars().any(|c| c.is_control() || "<>&\\\"".contains(c)) {
        return Err(format!("skin.json: {what} has to be plain words, {max} letters at most"));
    }
    Ok(s.to_string())
}

fn palette(manifest: &Value) -> Result<Vec<(String, Rgb)>, String> {
    let list = manifest["palette"].as_array().filter(|l| (1..=200).contains(&l.len())).ok_or("manifest.json has no palette")?;
    let mut out: Vec<(String, Rgb)> = Vec::new();
    for c in list {
        let name = c["slot"].as_str().unwrap_or("");
        if name.is_empty() || !name.chars().all(|c| c.is_ascii_lowercase() || c.is_ascii_digit() || "_-".contains(c)) {
            return Err(format!("manifest.json: {name:?} can't be a colour's name"));
        }
        if name == "clear" {
            continue; // nothing is drawn there, whatever its value says
        }
        if out.iter().any(|(n, _)| n == name) {
            return Err(format!("manifest.json has the colour {name} twice"));
        }
        let hex = c["hex"].as_str().unwrap_or("");
        out.push((name.to_string(), full_hex(hex).ok_or_else(|| format!("manifest.json: {hex:?} for {name} is not a colour like #a1b2c3"))?));
    }
    match SLOTS.iter().find(|s| !out.iter().any(|(n, _)| n == *s)) {
        Some(s) => Err(format!("manifest.json lacks the colour {s}")),
        None => Ok(out),
    }
}

/// The lines for one state.
fn sayings(v: &serde_json::Value, state: &str) -> Result<Vec<String>, String> {
    let list = v.as_array().filter(|l| (1..=20).contains(&l.len())).ok_or_else(|| format!("skin.json has no lines for {state}"))?;
    list.iter().map(|l| words(l, state, 40)).collect()
}

/// Reads and checks the pack in `dir`.
pub fn load(dir: &Path) -> Result<Pack, String> {
    read(dir).map_err(|e| format!("the pack {} is refused: {e}", dir.file_name().unwrap_or(dir.as_os_str()).to_string_lossy()))
}

fn read(dir: &Path) -> Result<Pack, String> {
    if !dir.is_dir() {
        return Err("there is no such folder".into());
    }
    let mut r = Reader { dir, slots: Vec::new(), files: Vec::new() };
    let m = r.json("manifest.json", ART_FORMAT)?;
    r.slots = palette(&m)?;
    let name = m["skin"].as_str().filter(|n| is_name(n)).ok_or("manifest.json has no good name in skin")?.to_string();
    if name == "off" || name == "list" {
        return Err(format!("a skin can't be called {name}"));
    }

    let s = r.json("skin.json", SKIN_FORMAT)?;
    let (d, t) = (&s["desktop"], &s["terminal"]);
    let hue = |k: &str| r.paint(&t[k], k);
    let terminal = Terminal {
        screen: hue("screen")?,
        text: hue("text")?,
        accent: hue("accent")?,
        muted: hue("muted")?,
        hues: [hue("red")?, hue("green")?, hue("blue")?, hue("magenta")?, hue("cyan")?],
    };
    let (bar, bar_text) = (r.paint(&d["bar"], "bar")?, r.paint(&d["bar_text"], "bar_text")?);
    let (panel, panel_text) = (r.paint(&d["panel"], "panel")?, r.paint(&d["panel_text"], "panel_text")?);
    let (frame, frame_quiet) = (r.paints(&s["frame"], "frame")?, r.paints(&s["frame_quiet"], "frame_quiet")?);
    let (strip, strip_quiet) = (r.paints(&s["strip"], "strip")?, r.paints(&s["strip_quiet"], "strip_quiet")?);
    let mut lines = BTreeMap::new();
    for state in STATES {
        lines.insert(state.to_string(), sayings(&s["lines"][state], state)?);
    }
    let f = &s["font"];
    let font = Font {
        file: f["file"].as_str().unwrap_or("").to_string(),
        license: f["license"].as_str().unwrap_or("").to_string(),
        family: f["family"].as_str().unwrap_or("").to_string(),
        size: f["size"].as_u64().filter(|n| (6..=32).contains(n)).ok_or("skin.json: the font's size has to be 6 to 32")? as u32,
    };
    if font.family.is_empty() || font.family.len() > 60 || !font.family.chars().all(|c| c.is_ascii_alphanumeric() || c == ' ') {
        return Err("skin.json: the font needs its family's name, in plain letters".into());
    }
    if !(font.file.ends_with(".otf") || font.file.ends_with(".ttf")) || !font.license.ends_with(".txt") {
        return Err("skin.json: the font has to be an .otf or .ttf file with its license as .txt".into());
    }
    r.bytes(&font.file)?;
    r.bytes(&font.license)?;

    let piece = |k: &str| m["pieces"][k]["file"].as_str().map(str::to_string).ok_or_else(|| format!("manifest.json has no {k}"));
    let wallpaper = r.art(&piece("wallpaper")?, Some(ROOM))?;
    if (0..ROOM.1).any(|y| (0..ROOM.0).any(|x| wallpaper.at(x, y).is_none())) {
        return Err("the wallpaper has see-through pixels".into());
    }
    let card = r.art(&piece("frame")?, Some((CELL, CELL)))?;
    let card_needs = r.art(&piece("frame_needs")?, Some((CELL, CELL)))?;
    let mut skies = Vec::new();
    for time in ["day", "evening", "night", "morning"] {
        let Ok(file) = piece(&format!("window_{time}")) else { continue };
        let art = r.art(&file, None)?;
        let at = &m["pieces"][format!("window_{time}")]["place_at"];
        let at = match (at[0].as_u64(), at[1].as_u64()) {
            (Some(x), Some(y)) if x + u64::from(art.width) <= ROOM.0.into() && y + u64::from(art.height) <= ROOM.1.into() => (x as u32, y as u32),
            _ => return Err(format!("{file} doesn't stand inside the room")),
        };
        skies.push(Sky { time: time.to_string(), art, at });
    }
    let list = m["creatures"]["files"].as_object().filter(|l| (1..=40).contains(&l.len())).ok_or("manifest.json has no creatures")?;
    let mut creatures = BTreeMap::new();
    for (creature, files) in list {
        if !is_name(creature) {
            return Err(format!("{creature:?} can't be a creature's name"));
        }
        let mut states = BTreeMap::new();
        for state in STATES {
            let file = files[state].as_str().ok_or_else(|| format!("{creature} has no drawing for {state}"))?;
            states.insert(state.to_string(), (file.to_string(), r.art(file, Some((CELL, CELL)))?));
        }
        creatures.insert(creature.clone(), states);
    }
    let mut creature_lines = BTreeMap::new();
    for (creature, own) in s["creature_lines"].as_object().into_iter().flatten() {
        if !creatures.contains_key(creature) {
            return Err(format!("skin.json has lines for {creature:?}, which is not a creature of the pack"));
        }
        let mut by_state = BTreeMap::new();
        for (state, list) in own.as_object().into_iter().flatten() {
            if !STATES.contains(&state.as_str()) {
                return Err(format!("skin.json has lines of {creature} for {state:?}, which is no state"));
            }
            by_state.insert(state.clone(), sayings(list, state)?);
        }
        creature_lines.insert(creature.clone(), by_state);
    }
    let sleep_rows = match &s["sleep_rows"] {
        Value::Null => 0,
        n => n.as_u64().filter(|n| *n < CELL as u64).ok_or("skin.json: sleep_rows has to be 0 to 23")? as u32,
    };
    let title = words(&s["title"], "title", 24)?;
    Ok(Pack { dir: dir.to_path_buf(), name, title, slots: r.slots, bar, bar_text, panel, panel_text, terminal, frame, frame_quiet, strip, strip_quiet, font, lines, creature_lines, sleep_rows, wallpaper, skies, card, card_needs, creatures, files: r.files })
}

/// The folder where installed packs are, one folder for each.
pub struct Shelf {
    pub dir: PathBuf,
}

impl Shelf {
    pub fn names(&self) -> Vec<String> {
        let mut out: Vec<String> = std::fs::read_dir(&self.dir)
            .map(|d| d.flatten().filter(|e| e.path().join("skin.json").is_file()).filter_map(|e| e.file_name().into_string().ok()).filter(|n| is_name(n)).collect())
            .unwrap_or_default();
        out.sort();
        out
    }

    pub fn has(&self, name: &str) -> bool {
        is_name(name) && self.dir.join(name).join("skin.json").is_file()
    }

    pub fn load(&self, name: &str) -> Result<Pack, String> {
        if !self.has(name) {
            return Err(format!("there is no skin called {name:?}; `eggentic-theme skin list` shows them"));
        }
        let pack = load(&self.dir.join(name))?;
        if pack.name != name {
            return Err(format!("the pack in the folder {name} calls itself {}", pack.name));
        }
        Ok(pack)
    }

    /// Checks the pack in `from` and copies the files it needs. An installed pack of that name is
    /// replaced in one step, or stays as it is when anything goes wrong.
    pub fn install(&self, from: &Path) -> Result<Pack, String> {
        let pack = load(from)?;
        let (new, old) = (self.dir.join(format!(".{}.new", pack.name)), self.dir.join(format!(".{}.old", pack.name)));
        let to = self.dir.join(&pack.name);
        let io = |p: &Path, e: std::io::Error| format!("{}: {e}", p.display());
        for d in [&new, &old] {
            if d.exists() {
                std::fs::remove_dir_all(d).map_err(|e| io(d, e))?;
            }
        }
        for f in &pack.files {
            let target = new.join(f);
            let parent = target.parent().unwrap_or(&new);
            std::fs::create_dir_all(parent).map_err(|e| io(parent, e))?;
            let bytes = std::fs::read(from.join(f)).map_err(|e| io(&from.join(f), e))?;
            std::fs::write(&target, bytes).map_err(|e| io(&target, e))?;
        }
        load(&new)?;
        if to.exists() {
            std::fs::rename(&to, &old).map_err(|e| io(&to, e))?;
        }
        if let Err(e) = std::fs::rename(&new, &to) {
            let _ = std::fs::rename(&old, &to);
            return Err(io(&to, e));
        }
        let _ = std::fs::remove_dir_all(&old);
        self.load(&pack.name)
    }
}
