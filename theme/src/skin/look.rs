//! A skin's colours, worked out from its pack: the pack's own, or turned towards the theme that
//! was on, and a mood over either. Every text is then checked against what lies behind it.
//!
//! Two things never change: the creatures keep their colours, and `needs` stays the pack's own,
//! because it is the one colour that says "you are needed" and it may not sound like anything else.

use crate::color::{from_hsl, luminance, mix, Rgb};
use crate::contrast::ratio;
use crate::mood::colors::{checks, reshape};
use crate::mood::values::Colors;
use crate::omarchy::Palette;
use crate::readable::{lift, sink, DIM_MIN, TEXT_MIN};

use super::pack::{Pack, Paint};

/// Above this luminance a background is light, and text on it has to go darker to be read.
const LIGHT: f64 = 0.18;
const WHITE: Rgb = Rgb::new(255, 255, 255);

#[derive(Debug, Clone, PartialEq)]
pub struct Look {
    /// The pack's palette, in its order, as it is drawn now.
    pub slots: Vec<Rgb>,
    pub bar: Rgb,
    pub bar_text: Rgb,
    pub bar_accent: Rgb,
    pub panel: Rgb,
    pub panel_text: Rgb,
    pub panel_muted: Rgb,
    pub panel_accent: Rgb,
    pub panel_edge: Rgb,
    pub needs: Rgb,
    pub needs_text: Rgb,
    pub frame: [Rgb; 3],
    pub frame_quiet: [Rgb; 3],
    pub strip: [Rgb; 9],
    pub strip_quiet: [Rgb; 9],
    pub strip_text: Rgb,
    pub strip_text_quiet: Rgb,
    pub terminal: Palette,
}

/// `c` made lighter or darker until it reads on `bg`.
pub fn fit(c: Rgb, bg: Rgb, min: f64) -> Rgb {
    if luminance(bg) > LIGHT { sink(c, bg, min) } else { lift(c, bg, min) }
}

/// How the pack's hues move towards a theme: turned by the way from accent to accent, and greyer
/// for a grey theme.
fn towards(accent: Rgb, theme: &Palette) -> impl Fn(Rgb) -> Rgb {
    let (h0, _, _) = accent.hsl();
    let (h1, s1, _) = theme.accent.hsl();
    let grey = (s1 / 0.25).clamp(0.0, 1.0);
    let turn = if s1 < 0.05 { 0.0 } else { h1 - h0 };
    move |c| {
        let (h, s, l) = c.hsl();
        from_hsl((h + turn).rem_euclid(360.0), s * grey, l)
    }
}

/// The terminal's colours from the pack.
fn terminal(pack: &Pack, paint: &dyn Fn(Paint) -> Rgb, needs: Rgb) -> Palette {
    let t = &pack.terminal;
    let bg = paint(t.screen);
    let text = lift(paint(t.text), bg, TEXT_MIN);
    let accent = lift(paint(t.accent), bg, TEXT_MIN);
    let [red, green, blue, magenta, cyan] = t.hues.map(|c| lift(paint(c), bg, TEXT_MIN));
    let yellow = lift(needs, bg, TEXT_MIN);
    let bright = |c: Rgb| mix(c, WHITE, 0.2);
    let muted = lift(paint(t.muted), bg, DIM_MIN);
    Palette {
        accent,
        cursor: text,
        foreground: text,
        background: bg,
        selection_foreground: text,
        selection_background: sink(mix(bg, accent, 0.35), text, TEXT_MIN),
        colors: [
            bg, red, green, yellow, blue, magenta, cyan, text, //
            muted, bright(red), bright(green), bright(yellow), bright(blue), bright(magenta), bright(cyan), text,
        ],
    }
}

/// The colours of `pack`. `theme` is the one that was on, when the skin should follow it.
pub fn look(pack: &Pack, theme: Option<&Palette>, mood: Option<&Colors>) -> Result<Look, String> {
    let accent = match pack.terminal.accent {
        Paint::Slot(i) => pack.slots[i].1,
        Paint::Own(c) => c,
    };
    let turned: Box<dyn Fn(Rgb) -> Rgb> = match theme {
        Some(t) => Box::new(towards(accent, t)),
        None => Box::new(|c| c),
    };
    let own = |c: Rgb| match mood {
        Some(m) => {
            let (h, s, l) = turned(c).hsl();
            from_hsl(h, (s * (1.0 + 0.5 * m.saturation)).clamp(0.0, 1.0), l)
        }
        None => turned(c),
    };
    let slots: Vec<Rgb> = pack.slots.iter().map(|(n, c)| if n.starts_with("needs") { *c } else { own(*c) }).collect();
    let paint = |p: Paint| match p {
        Paint::Slot(i) => slots[i],
        Paint::Own(c) => own(c),
    };
    let slot = |n: &str| slots[pack.number(n).unwrap_or(0)];
    let needs = slot("needs");

    let mut terminal = match theme {
        // The theme's own terminal, with the warning colour of the skin.
        Some(t) => {
            let mut p = t.clone();
            let bg = p.background;
            p.colors[3] = lift(needs, bg, TEXT_MIN);
            p.colors[11] = mix(p.colors[3], WHITE, 0.2);
            for c in p.colors[1..].iter_mut().chain([&mut p.accent, &mut p.foreground, &mut p.cursor]) {
                *c = lift(*c, bg, TEXT_MIN);
            }
            p.selection_foreground = lift(p.selection_foreground, bg, TEXT_MIN);
            p.selection_background = sink(p.selection_background, p.selection_foreground, TEXT_MIN);
            p
        }
        None => terminal(pack, &|p| match p {
            Paint::Slot(i) => pack.slots[i].1,
            Paint::Own(c) => c,
        }, needs),
    };
    if let Some(m) = mood {
        terminal = reshape(&terminal, m)?;
        terminal.colors[3] = lift(needs, terminal.background, TEXT_MIN);
        terminal.colors[11] = mix(terminal.colors[3], WHITE, 0.2);
    }

    let (bar, panel) = (paint(pack.bar), paint(pack.panel));
    let bar_text = fit(paint(pack.bar_text), bar, TEXT_MIN);
    let panel_text = fit(paint(pack.panel_text), panel, TEXT_MIN);
    let strip = pack.strip.map(&paint);
    let strip_quiet = pack.strip_quiet.map(&paint);
    let best = |bg: Rgb, from: &[Rgb]| from.iter().copied().max_by(|a, b| ratio(*a, bg).total_cmp(&ratio(*b, bg))).unwrap_or(bar_text);
    let needs_text = best(needs, &[slot("needs_ink"), slot("ink"), slot("paper")]);
    let l = Look {
        bar,
        bar_text,
        bar_accent: fit(terminal.accent, bar, TEXT_MIN),
        panel,
        panel_text,
        panel_muted: fit(slot("muted"), panel, TEXT_MIN),
        panel_accent: fit(terminal.accent, panel, TEXT_MIN),
        panel_edge: slot("panel_edge"),
        needs,
        needs_text: fit(needs_text, needs, TEXT_MIN),
        frame: pack.frame.map(&paint),
        frame_quiet: pack.frame_quiet.map(&paint),
        // The words stand on the middle of the strip.
        strip_text: fit(bar_text, strip[4], TEXT_MIN),
        strip_text_quiet: fit(mix(bar_text, strip_quiet[4], 0.25), strip_quiet[4], TEXT_MIN),
        strip,
        strip_quiet,
        terminal,
        slots,
    };
    let faint = faint(&l);
    if !faint.is_empty() {
        return Err(format!("the skin {} can't be read in these colours: {}", pack.name, faint.join(", ")));
    }
    Ok(l)
}

/// Every text that doesn't read well enough on what lies behind it.
pub fn faint(l: &Look) -> Vec<String> {
    let pairs = [
        ("the bar's text", l.bar_text, l.bar),
        ("the bar's accent", l.bar_accent, l.bar),
        ("a panel's text", l.panel_text, l.panel),
        ("a panel's quiet text", l.panel_muted, l.panel),
        ("a panel's accent", l.panel_accent, l.panel),
        ("needs you", l.needs_text, l.needs),
        ("a window's title", l.strip_text, l.strip[4]),
        ("a quiet window's title", l.strip_text_quiet, l.strip_quiet[4]),
    ];
    let mut out: Vec<String> = pairs.iter().filter(|(_, c, bg)| ratio(*c, *bg) < TEXT_MIN).map(|(w, c, bg)| format!("{w} ({} on {}, {:.1}:1)", c.hex(), bg.hex(), ratio(*c, *bg))).collect();
    out.extend(checks(&l.terminal).into_iter().filter(|c| !c.pass()).map(|c| format!("the terminal's {} ({:.1}:1)", c.what, c.value)));
    out
}
