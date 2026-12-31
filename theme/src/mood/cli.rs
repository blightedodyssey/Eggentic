//! `eggentic-theme mood ...`: the words for a mood in, the checked values and the desktop change
//! out. See `theme/MOODS.md`.

use std::io::Read;

use crate::env::Env;
use crate::skin::cli as skin;
use crate::skin::desktop::SKIN_THEME;

use super::colors::{checks, over_cap, reshape};
use super::desktop::{self, Places, Runner, MOOD_THEME};
use super::store::{Record, Store};
use super::values::from_answer;
use super::agent;

pub const USAGE: &str = "usage: eggentic-theme mood \"WORDS\" [--dry-run] [--base THEME]   ask the agent, check its values, put the mood on\n\
\x20      eggentic-theme mood --values FILE|- [--dry-run] [--base THEME]   the same with values you give\n\
\x20      eggentic-theme mood last              the last mood again, no agent\n\
\x20      eggentic-theme mood save NAME [--force]   give the last mood a name\n\
\x20      eggentic-theme mood use NAME          a named mood, no agent\n\
\x20      eggentic-theme mood list | forget NAME | off";

/// Everything the command needs from outside, so the tests can stand in for it.
pub struct World<'a> {
    pub env: &'a Env,
    pub runner: &'a mut dyn Runner,
    pub ask: &'a mut dyn FnMut(&str) -> Result<String, String>,
    pub stdin: &'a mut dyn Read,
}

pub fn run(rest: &[String], w: &mut World) -> Result<String, String> {
    let places = Places::from_env(w.env)?;
    let store = Store { dir: places.moods.clone() };
    let one = |what: &str| rest.get(1).cloned().ok_or_else(|| format!("mood {what} needs a name\n{USAGE}"));
    match rest.first().map(String::as_str) {
        None | Some("--help") | Some("-h") => Ok(USAGE.into()),
        Some("list") => {
            let names = store.list();
            Ok(if names.is_empty() { "no named moods yet; `eggentic-theme mood save NAME` names the last one".into() } else { names.join("\n") })
        }
        Some("save") => {
            let r = store.save(&one("save")?, rest.iter().any(|a| a == "--force"))?;
            Ok(format!("the last mood is now called {}; bring it back with: eggentic-theme mood use {0}", r.name.unwrap_or_default()))
        }
        Some("forget") => Ok(format!("forgot the mood {}", store.forget(&one("forget")?)?)),
        Some("last") => {
            let r = store.last()?;
            put_on(&places, &store, w, r.clone(), false)
        }
        Some("use") => {
            let mut r = store.named(&one("use")?)?;
            r.base = base_name(&places, &store, w, None)?;
            put_on(&places, &store, w, r, false)
        }
        Some("off") => {
            let mut done = Vec::new();
            if skin::is_on(w.env, w.runner) {
                if places.toggles.join(desktop::LOOK_FILE).exists() || skin::has_mood(w.env, w.runner) {
                    desktop::put_look(&places, w.runner, None)?;
                    done = skin::set_mood(w.env, w.runner, None)?;
                }
            } else if places.current_theme().ok().as_deref() == Some(MOOD_THEME) {
                done = desktop::off(&places, w.runner, &store.last()?.base)?;
            } else if places.toggles.join(desktop::LOOK_FILE).exists() {
                done = desktop::off(&places, w.runner, &places.current_theme()?)?;
            }
            Ok(if done.is_empty() { "no mood is on; nothing was changed".into() } else { done.join("\n") })
        }
        Some(_) => {
            let (mut words, mut values, mut base, mut dry) = (None, None, None, false);
            let mut it = rest.iter();
            while let Some(a) = it.next() {
                match a.as_str() {
                    "--dry-run" => dry = true,
                    "--values" => values = Some(it.next().ok_or("--values needs a file or -")?.clone()),
                    "--base" => base = Some(it.next().ok_or("--base needs a theme")?.clone()),
                    _ if !a.starts_with("--") && words.is_none() => words = Some(a.clone()),
                    _ => return Err(format!("unknown argument {a}\n{USAGE}")),
                }
            }
            let text = agent::clean(words.as_deref().unwrap_or(""));
            let mood = match values {
                Some(f) => from_answer(&read_values(&f, w.stdin)?)?,
                None if !text.is_empty() => from_answer(&(w.ask)(&agent::prompt(&text))?)?,
                None => return Err(USAGE.into()),
            };
            let r = Record { text, mood, base: base_name(&places, &store, w, base.as_deref())?, name: None };
            put_on(&places, &store, w, r, dry)
        }
    }
}

fn read_values(f: &str, stdin: &mut dyn Read) -> Result<String, String> {
    let mut s = String::new();
    if f == "-" {
        stdin.take(64 * 1024).read_to_string(&mut s).map_err(|e| format!("stdin: {e}"))?;
        return Ok(s);
    }
    std::fs::read_to_string(f).map_err(|e| format!("{f}: {e}"))
}

/// The theme the colours come from: the one given, else the one that is on, else (when the mood's
/// own theme or a skin is on) the one the last mood was made from.
fn base_name(places: &Places, store: &Store, w: &mut World, given: Option<&str>) -> Result<String, String> {
    if let Some(g) = given {
        return Ok(g.to_string());
    }
    let mut current = places.current_theme()?;
    if current == SKIN_THEME {
        current = skin::theme_below(w.env, w.runner)?;
    }
    if current == MOOD_THEME {
        return Ok(store.last()?.base);
    }
    Ok(current)
}

fn put_on(places: &Places, store: &Store, w: &mut World, r: Record, dry: bool) -> Result<String, String> {
    let base_dir = places.theme_dir(&r.base)?;
    let (base, from) = places.base_palette(w.runner, &r.base, &base_dir)?;
    let palette = reshape(&base, &r.mood.colors)?;
    let list = checks(&palette);
    let failed: Vec<_> = list.iter().filter(|c| !c.pass()).collect();
    if !failed.is_empty() {
        return Err(format!("the colours don't read well enough, so nothing was changed: {failed:?}"));
    }
    let lowest = list.iter().filter(|c| c.min > 3.0).map(|c| c.value).fold(f64::INFINITY, f64::min);
    let c8 = list.iter().find(|c| c.what == "color8").map(|c| c.value).unwrap_or(0.0);
    let mut lines = vec![
        format!("mood values, all in range:\n{}", serde_json::to_string_pretty(&r.mood.to_json()).unwrap_or_default()),
        format!("colours from the theme {} ({from})", r.base),
        format!("readability: {} of {} checks pass; lowest text {lowest:.2}:1 (needs 4.5), color8 {c8:.2}:1 (needs 3)", list.len(), list.len()),
        format!("background {} (lightness {:.2}), foreground {}, accent {}", palette.background.hex(), palette.background.hsl().2, palette.foreground.hex(), palette.accent.hex()),
    ];
    let over = over_cap(&palette, &r.mood.colors);
    if !over.is_empty() {
        lines.push(format!("note: readability lifted {} past the mood's lightest text", over.join(", ")));
    }
    if dry {
        lines.push(format!("colors.toml it would write:\n{}", crate::omarchy::colors_toml(&palette).trim_end()));
        lines.push("dry run: nothing was changed".into());
        return Ok(lines.join("\n"));
    }
    if skin::is_on(w.env, w.runner) {
        // The skin stays, and its colours follow the mood.
        // Its drawn frame takes the border's place.
        let mut mood = r.mood.clone();
        mood.spacing.border_size = 0;
        let look = std::fs::read_to_string(places.toggles.join(desktop::LOOK_FILE)).ok();
        lines.extend(desktop::settings(places, w.runner, &mood)?);
        match skin::set_mood(w.env, w.runner, Some(mood.colors)) {
            Ok(done) => lines.extend(done),
            Err(e) => {
                desktop::put_look(places, w.runner, look.as_deref())?;
                return Err(e);
            }
        }
    } else {
        lines.extend(desktop::apply(places, w.runner, &r.mood, &base_dir, &palette)?);
    }
    store.set_last(&r)?;
    lines.push("back to this mood any time: eggentic-theme mood last (Super+Ctrl+M); keep it: eggentic-theme mood save NAME".into());
    Ok(lines.join("\n"))
}
