//! Draws Omarchy's theme folder from a pack and its colours: `theme.toml`, the windows' frames and
//! title strips, the cards' frame, the room as wallpaper, the font and the picture for Omarchy's
//! theme picker. This is the only place that knows how a skin looks to Omarchy.

use std::fmt::Write as _;
use std::path::Path;

use crate::color::Rgb;
use crate::omarchy::colors_toml;

use super::look::Look;
use super::pack::{Art, Pack, CELL, CORNER, ROOM};

/// A pixel of the drawings on the screen, in the frames and strips of windows.
const PIXEL: u32 = 3;
/// The room above the windows. With the strip and the frame below it, 72 pixels: a creature of 24
/// at three times its size.
pub const ROOM_ABOVE: u32 = 36;
/// The frame around the shell's cards: the corners of 8 pixels at twice their size.
pub const CARD: u32 = CORNER * 2;

pub type Canvas = image::RgbaImage;

fn rgba(c: Rgb) -> image::Rgba<u8> {
    image::Rgba([c.r, c.g, c.b, 255])
}

fn svg(width: u32, height: u32, body: &str) -> String {
    format!("<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"{width}\" height=\"{height}\" viewBox=\"0 0 {width} {height}\" shape-rendering=\"crispEdges\">{body}</svg>\n")
}

fn rect(body: &mut String, (x, y, w, h): (u32, u32, u32, u32), c: Rgb) {
    let _ = write!(body, "<rect x=\"{x}\" y=\"{y}\" width=\"{w}\" height=\"{h}\" fill=\"{}\"/>", c.hex());
}

/// Three rings around nothing: 3 pixels wide, with 3 between the corners.
pub fn frame_svg(rings: [Rgb; 3]) -> String {
    let side = 9 * PIXEL;
    let mut body = String::new();
    for (i, c) in rings.into_iter().enumerate() {
        let (a, b) = (i as u32 * PIXEL, side - i as u32 * PIXEL);
        rect(&mut body, (a, a, b - a, PIXEL), c);
        rect(&mut body, (a, b - PIXEL, b - a, PIXEL), c);
        rect(&mut body, (a, a + PIXEL, PIXEL, b - a - 2 * PIXEL), c);
        rect(&mut body, (b - PIXEL, a + PIXEL, PIXEL, b - a - 2 * PIXEL), c);
    }
    svg(side, side, &body)
}

/// The title strip: rows of one colour, because Omarchy stretches it over the whole width.
pub fn strip_svg(rows: [Rgb; 9]) -> String {
    let mut body = String::new();
    for (i, c) in rows.into_iter().enumerate() {
        rect(&mut body, (0, i as u32 * PIXEL, 9 * PIXEL, PIXEL), c);
    }
    svg(9 * PIXEL, 9 * PIXEL, &body)
}

/// The cards' frame from the pack's drawing, one rectangle for each run of equal pixels. Its middle
/// stays open: the card's own background is there.
pub fn card_svg(art: &Art, slots: &[Rgb]) -> String {
    let mut body = String::new();
    for y in 0..CELL {
        let mut x = 0;
        while x < CELL {
            let middle = |x: u32| (CORNER..CELL - CORNER).contains(&x) && (CORNER..CELL - CORNER).contains(&y);
            let c = art.at(x, y).filter(|_| !middle(x));
            let mut end = x + 1;
            while end < CELL && art.at(end, y).filter(|_| !middle(end)) == c {
                end += 1;
            }
            if let Some(c) = c {
                rect(&mut body, (x, y, end - x, 1), slots[c]);
            }
            x = end;
        }
    }
    svg(CELL, CELL, &body)
}

fn stamp(to: &mut Canvas, art: &Art, slots: &[Rgb], at: (u32, u32)) {
    for y in 0..art.height {
        for x in 0..art.width {
            if let Some(c) = art.at(x, y) {
                if at.0 + x < to.width() && at.1 + y < to.height() {
                    to.put_pixel(at.0 + x, at.1 + y, rgba(slots[c]));
                }
            }
        }
    }
}

pub fn enlarge(img: &Canvas, by: u32) -> Canvas {
    Canvas::from_fn(img.width() * by, img.height() * by, |x, y| *img.get_pixel(x / by, y / by))
}

/// The cards' frame and the one for a card that needs you, as pictures for the panel.
pub fn cards(pack: &Pack, look: &Look) -> (Canvas, Canvas) {
    let one = |art: &Art| {
        let mut c = Canvas::new(CELL, CELL);
        stamp(&mut c, art, &look.slots, (0, 0));
        enlarge(&c, CARD / CORNER)
    };
    (one(&pack.card), one(&pack.card_needs))
}

/// The room at each time of the day, the day first: file name and drawing, still small.
pub fn rooms(pack: &Pack, look: &Look) -> Vec<(String, Canvas)> {
    let mut empty = Canvas::new(ROOM.0, ROOM.1);
    stamp(&mut empty, &pack.wallpaper, &look.slots, (0, 0));
    if pack.skies.is_empty() {
        return vec![(format!("{}.png", pack.name), empty)];
    }
    let one = |(i, sky): (usize, &super::pack::Sky)| {
        let mut room = empty.clone();
        stamp(&mut room, &sky.art, &look.slots, sky.at);
        (format!("{}-{}-{}.png", pack.name, i + 1, sky.time), room)
    };
    pack.skies.iter().enumerate().map(one).collect()
}

/// A drawing in one of its nine parts' ways: corners once, edges and middle repeated.
fn nine(to: &mut Canvas, art: &Art, slots: &[Rgb], (x0, y0, w, h): (u32, u32, u32, u32)) {
    let part = |i: u32, len: u32| match i {
        i if i < CORNER => i,
        i if i >= len - CORNER => CELL - (len - i),
        i => CORNER + (i - CORNER) % (CELL - 2 * CORNER),
    };
    for y in 0..h {
        for x in 0..w {
            if let Some(c) = art.at(part(x, w), part(y, h)) {
                to.put_pixel(x0 + x, y0 + y, rgba(slots[c]));
            }
        }
    }
}

/// The desktop in this skin as one picture, drawn from the pack's own files: the room, the bar, two
/// windows, a card and the card that needs you. Bars stand for words.
pub fn preview(pack: &Pack, look: &Look) -> Canvas {
    let mut p = rooms(pack, look).remove(0).1;
    let fill = |p: &mut Canvas, (x, y, w, h): (u32, u32, u32, u32), c: Rgb| {
        for y in y..y + h {
            for x in x..x + w {
                p.put_pixel(x, y, rgba(c));
            }
        }
    };
    let own: Vec<Rgb> = pack.slots.iter().map(|(_, c)| *c).collect();
    fill(&mut p, (0, 0, ROOM.0, 9), look.bar);
    for (x, w) in [(5, 14), (24, 8), (300, 40), (585, 22), (613, 22)] {
        fill(&mut p, (x, 3, w, 3), look.bar_text);
    }
    let t = &look.terminal;
    let mut window = |x: u32, w: u32, rings: [Rgb; 3], strip: [Rgb; 9], title: Rgb| {
        let (y, h) = (14, 200);
        for (i, c) in rings.into_iter().enumerate() {
            let i = i as u32;
            fill(&mut p, (x + i, y + i, w - 2 * i, h - 2 * i), c);
        }
        for (i, c) in strip.into_iter().enumerate() {
            fill(&mut p, (x + 3, y + 3 + i as u32, w - 6, 1), c);
        }
        fill(&mut p, (x + 8, y + 6, 34, 3), title);
        fill(&mut p, (x + 3, y + 12, w - 6, h - 15), t.background);
        let words = [t.accent, t.foreground, t.colors[2], t.colors[4], t.colors[8], t.colors[5], t.foreground, t.colors[6], t.colors[1]];
        for (i, c) in words.into_iter().enumerate() {
            let i = i as u32;
            fill(&mut p, (x + 9, y + 20 + i * 8, 18 + (i * 37) % 60, 3), t.colors[2 + (i as usize % 5)]);
            fill(&mut p, (x + 32 + (i * 37) % 60, y + 20 + i * 8, 30 + (i * 23) % 50, 3), c);
        }
    };
    window(4, 300, look.frame, look.strip, look.strip_text);
    window(310, 180, look.frame_quiet, look.strip_quiet, look.strip_text_quiet);
    let cards = [("waiting", &pack.card_needs), ("working", &pack.card), ("done", &pack.card)];
    for (i, (state, frame)) in cards.into_iter().enumerate() {
        let y = 14 + i as u32 * 48;
        nine(&mut p, frame, &look.slots, (496, y, 140, 44));
        if let Some((_, art)) = pack.creatures.values().nth(i * 4 % pack.creatures.len()).and_then(|c| c.get(state)) {
            stamp(&mut p, art, &own, (506, y + 10));
        }
        let (words, quiet) = if state == "waiting" { (look.needs_text, look.needs_text) } else { (look.panel_text, look.panel_muted) };
        fill(&mut p, (536, y + 12, 50, 3), words);
        fill(&mut p, (536, y + 19, 76, 3), quiet);
        if state == "waiting" {
            fill(&mut p, (536, y + 26, 60, 9), look.needs_text);
            fill(&mut p, (542, y + 29, 30, 3), look.needs);
        }
    }
    p
}

fn theme_toml(pack: &Pack, l: &Look) -> String {
    let mut t = format!(
        "# Made by `eggentic-theme skin {name}`. `eggentic-theme skin off` takes it away.\n\
         [theme]\nname = \"Eggentic: {title}\"\nmode = \"dark\"\n\n\
         [hyprland]\ngaps_in = 6\ngaps_out = [{top}, 10, 10, 10]\nrounding = 0\n\n\
         [hyprland.blur]\nenabled = false\n\n[hyprland.shadow]\nenabled = false\n\n\
         [windows.titlebar]\nheight = {side}\ncolor = \"{strip}\"\ncolor_inactive = \"{quiet}\"\nimage = \"art/strip.svg\"\nimage_inactive = \"art/strip-quiet.svg\"\n\
         icon = false\ntitle = true\nfont = \"{font}\"\nfont_size = {size}\nalign = \"left\"\ntext_color = \"{text}\"\ntext_color_inactive = \"{text_quiet}\"\npadding = 9\nbuttons = []\n\n\
         [windows.frame]\nimage = \"art/window.svg\"\nimage_inactive = \"art/window-quiet.svg\"\nsize = 9\nslice = 9\nrepeat = 9\n\n\
         [bar]\nbackground = \"opaque\"\n\n",
        name = pack.name,
        title = pack.title,
        side = 9 * PIXEL,
        top = ROOM_ABOVE,
        strip = l.strip[4].hex(),
        quiet = l.strip_quiet[4].hex(),
        font = pack.font.family,
        size = pack.font.size,
        text = l.strip_text.hex(),
        text_quiet = l.strip_text_quiet.hex(),
    );
    let mut table = |name: &str, rows: &[(&str, String)]| {
        let _ = writeln!(t, "[shell.{name}]");
        for (k, v) in rows {
            let _ = writeln!(t, "{k} = {v}");
        }
        t.push('\n');
    };
    let c = |c: Rgb| format!("\"{}\"", c.hex());
    let n = |n: &str| n.to_string();
    table("bar", &[("background", c(l.bar)), ("background_alpha", n("1.0")), ("text", c(l.bar_text)), ("active", c(l.bar_accent))]);
    let card = |framed: bool| {
        let mut rows = vec![("background", c(l.panel)), ("background_alpha", n("1.0")), ("text", c(l.panel_text)), ("border", c(l.panel_edge)), ("border_width", n("3")), ("border_alpha", n("1.0"))];
        if framed {
            rows.extend([("frame_image", n("\"art/card.svg\"")), ("frame_size", CARD.to_string()), ("frame_slice", CORNER.to_string()), ("frame_repeat", CORNER.to_string())]);
        }
        rows
    };
    // The chosen row is the panel turned over: it reads in every skin, and `needs` stays free.
    let chosen = || {
        vec![
            ("selected_background", c(l.panel_text)),
            ("selected_background_alpha", n("1.0")),
            ("selected_text", c(l.panel)),
            ("selected_border", c(l.panel_text)),
            ("selected_border_width", n("0")),
            ("selected_border_alpha", n("1.0")),
        ]
    };
    let red = c(super::look::fit(l.terminal.colors[1], l.panel, crate::readable::TEXT_MIN));
    table("popups", &card(true));
    table("tooltip", &card(false));
    table("notifications", &[card(true), vec![("countdown", c(l.panel_edge))]].concat());
    table("menu", &[card(true), chosen()].concat());
    table("launcher", &[card(true), chosen()].concat());
    table("polkit", &[card(true), vec![("border_error", red.clone()), ("text_error", red.clone()), ("accent", c(l.panel_accent))]].concat());
    table(
        "lock",
        &[
            card(false),
            vec![
                ("placeholder", c(l.panel_muted)),
                ("text_error", red.clone()),
                ("border_active", c(l.panel_edge)),
                ("border_error", red),
                ("selection", c(l.panel_accent)),
                ("selection_alpha", n("0.35")),
            ],
        ]
        .concat(),
    );
    let (ink, accent, edge) = (c(l.panel_text), c(l.panel_accent), c(l.panel_edge));
    table(
        "controls",
        &[
            ("normal_color", ink.clone()),
            ("normal_fill_alpha", n("0")),
            ("normal_border", edge),
            ("normal_border_width", n("2")),
            ("normal_border_alpha", n("1.0")),
            ("hover_cursor_color", ink.clone()),
            ("hover_cursor_fill_alpha", n("0.12")),
            ("hover_cursor_border", ink.clone()),
            ("hover_cursor_border_width", n("2")),
            ("hover_cursor_border_alpha", n("1.0")),
            ("focus_color", ink.clone()),
            ("focus_fill_alpha", n("0.12")),
            ("focus_border", ink.clone()),
            ("focus_border_width", n("2")),
            ("focus_border_alpha", n("1.0")),
            ("selected_color", accent.clone()),
            ("selected_fill_alpha", n("0.15")),
            ("selected_border", accent.clone()),
            ("selected_border_width", n("2")),
            ("selected_border_alpha", n("1.0")),
            ("pressed_fill_alpha", n("0.2")),
            ("field_border", ink),
            ("field_focus_border", accent.clone()),
            ("selection_color", accent),
            ("selection_fill_alpha", n("0.35")),
        ],
    );
    t.push_str("[colors]\n");
    // The names only: the old kind's keys and `mode` don't belong in a theme.toml.
    let colors = colors_toml(&l.terminal);
    let named = colors.split("\n# ").next().unwrap_or("");
    t.extend(named.lines().filter(|l| l.contains('=') && !l.starts_with("mode")).flat_map(|l| [l, "\n"]));
    t
}

/// How often a pixel of the room is repeated so that it fills a screen of this width.
pub fn room_scale(widest: u32) -> u32 {
    widest.div_ceil(ROOM.0).clamp(2, 6)
}

/// Writes the theme into the new folder `dir`.
pub fn write(dir: &Path, pack: &Pack, look: &Look, scale: u32) -> Result<(), String> {
    let io = |p: &Path, e: std::io::Error| format!("{}: {e}", p.display());
    for d in ["art", "backgrounds", "fonts"] {
        std::fs::create_dir_all(dir.join(d)).map_err(|e| io(&dir.join(d), e))?;
    }
    let text = |f: &str, t: String| std::fs::write(dir.join(f), t).map_err(|e| io(&dir.join(f), e));
    let png = |f: String, img: &Canvas| img.save(dir.join(&f)).map_err(|e| format!("{f}: {e}"));
    text("theme.toml", theme_toml(pack, look))?;
    text("art/window.svg", frame_svg(look.frame))?;
    text("art/window-quiet.svg", frame_svg(look.frame_quiet))?;
    text("art/strip.svg", strip_svg(look.strip))?;
    text("art/strip-quiet.svg", strip_svg(look.strip_quiet))?;
    text("art/card.svg", card_svg(&pack.card, &look.slots))?;
    text("art/card-needs.svg", card_svg(&pack.card_needs, &look.slots))?;
    for (file, room) in rooms(pack, look) {
        png(format!("backgrounds/{file}"), &enlarge(&room, scale))?;
    }
    png("preview.png".into(), &enlarge(&preview(pack, look), 3))?;
    for f in [&pack.font.file, &pack.font.license] {
        let to = dir.join("fonts").join(Path::new(f).file_name().unwrap_or_default());
        std::fs::copy(pack.dir.join(f), &to).map_err(|e| io(&to, e))?;
    }
    Ok(())
}
