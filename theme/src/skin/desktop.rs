//! Puts a skin on the desktop and takes it off again. What it touches, and nothing else:
//!
//! - the theme folder `eggentic-skin`, Eggentic's own, set with `omarchy-theme-set`;
//! - `zz-eggentic-skin.lua` in the folder Omarchy loads after the person's settings. It gives tiled
//!   windows the title strip that Omarchy otherwise keeps for floating ones;
//! - `state.json` and `now.json` in `~/.local/state/eggentic/skin`. The second tells the panel what
//!   is on;
//! - a mood's `eggentic-mood.lua` steps aside while the skin is on, and comes back with its theme.
//!
//! Every step that fails takes back the ones before it. A change that was cut off is marked in the
//! state file, and the next command, or `skin sync`, finishes it. No window is closed and no
//! program is stopped.

use std::fs::{File, TryLockError};
use std::path::{Path, PathBuf};
use std::time::{Duration, Instant};

use serde_json::json;

use crate::env::Env;
use crate::mood::desktop::{new_errors, reload, settings_errors, Places, Runner, LOOK_FILE, MOOD_THEME};

use super::build;
use super::look::{look, Look};
use super::pack::{Pack, Shelf};
use super::state::{gone, put, Before, State};

pub const SKIN_THEME: &str = "eggentic-skin";
pub const SKIN_FILE: &str = "zz-eggentic-skin.lua";
/// Marks the theme folder as Eggentic's. A folder of that name without it is never touched.
pub const MARKER: &str = ".eggentic-skin";
/// Set for the programs a skin starts, so Eggentic's own `theme-set` hook knows it isn't needed.
pub const BUSY: &str = "EGGENTIC_SKIN_BUSY";

/// Omarchy loads these files by name. This one comes after its switch for windows without gaps,
/// `window-no-gaps.lua`, so the creatures have their room above the windows there too.
const OLD_SKIN_FILE: &str = "eggentic-skin.lua";

fn skin_lua() -> String {
    format!(
        "-- Eggentic's skin. `eggentic-theme skin` writes this file and `eggentic-theme skin off` takes it\n\
         -- away. Omarchy gives title strips to floating windows only; in a skin, tiled ones have them too.\n\
         if hl.plugin.hyprbars then\n  hl.config({{ plugin = {{ hyprbars = {{ workspace_tag = \"\" }} }} }})\nend\n\n\
         -- Room above the windows for the creatures. The other sides stay as they are.\n\
         local gaps = hl.get_config(\"general.gaps_out\")\n\
         if type(gaps) == \"table\" and gaps.top < {top} then\n  gaps.top = {top}\n  hl.config({{ general = {{ gaps_out = gaps }} }})\nend\n",
        top = build::ROOM_ABOVE,
    )
}

pub struct Desk<'a> {
    pub places: Places,
    pub shelf: Shelf,
    /// `~/.local/state/eggentic/skin`.
    pub dir: PathBuf,
    pub runner: &'a mut dyn Runner,
}

/// A skin or its preview, ready to be written.
pub struct Drawn {
    pub pack: Pack,
    pub look: Look,
}

impl<'a> Desk<'a> {
    pub fn new(env: &Env, runner: &'a mut dyn Runner) -> Result<Desk<'a>, String> {
        let home = env.home.clone().ok_or("HOME is not set")?;
        let state = env.state_home.clone().unwrap_or_else(|| home.join(".local/state"));
        let shelf = match (&env.skins, &env.data_home) {
            (Some(s), _) => s.clone(),
            (None, Some(d)) => d.join("eggentic/skins"),
            (None, None) => home.join(".local/share/eggentic/skins"),
        };
        Ok(Desk { places: Places::from_env(env)?, shelf: Shelf { dir: shelf }, dir: state.join("eggentic/skin"), runner })
    }

    pub fn state_file(&self) -> PathBuf {
        self.dir.join("state.json")
    }

    pub fn now_file(&self) -> PathBuf {
        self.dir.join("now.json")
    }

    fn skin_file(&self) -> PathBuf {
        self.places.toggles.join(SKIN_FILE)
    }

    fn mood_file(&self) -> PathBuf {
        self.places.toggles.join(LOOK_FILE)
    }

    fn theme(&self) -> PathBuf {
        self.places.themes.join(SKIN_THEME)
    }

    /// Beside the themes folder, on the same disk, where Omarchy doesn't list them.
    fn beside(&self, end: &str) -> PathBuf {
        self.places.themes.with_file_name(format!("{SKIN_THEME}.{end}"))
    }

    /// One change at a time. Waits for the other one, at most `patience`.
    pub fn lock(&self, patience: Duration) -> Result<File, String> {
        let file = self.dir.join("lock");
        let io = |e: std::io::Error| format!("{}: {e}", file.display());
        std::fs::create_dir_all(&self.dir).map_err(io)?;
        let f = File::options().create(true).truncate(false).write(true).open(&file).map_err(io)?;
        let end = Instant::now() + patience;
        loop {
            match f.try_lock() {
                Ok(()) => return Ok(f),
                Err(TryLockError::WouldBlock) if Instant::now() < end => std::thread::sleep(Duration::from_millis(50)),
                Err(TryLockError::WouldBlock) => return Err("another change of the skin is still running; try again in a minute".into()),
                Err(TryLockError::Error(e)) => return Err(io(e)),
            }
        }
    }

    /// What is remembered. A skin that the person left by picking another theme is tidied up first.
    pub fn state(&mut self) -> Result<State, String> {
        let s = State::read(&self.state_file())?;
        if s.before.is_some() && !s.changing {
            if let Ok(theme) = self.places.current_theme() {
                if theme != SKIN_THEME {
                    self.left(&theme)?;
                    return Ok(State::default());
                }
            }
        }
        Ok(s)
    }

    /// The pack that a state shows: the mode's if it has one, else the skin's.
    pub fn shows(&self, s: &State) -> Option<String> {
        s.mode.iter().find(|m| self.shelf.has(m)).or(s.skin.as_ref()).cloned()
    }

    pub fn draw(&mut self, name: &str, s: &State, before: &str) -> Result<Drawn, String> {
        let pack = self.shelf.load(name)?;
        // A mode has colours of its own. Only the skin follows the theme.
        let theme = if s.theme_colors && s.skin.as_deref() == Some(name) {
            let dir = self.places.theme_dir(before)?;
            Some(self.places.base_palette(self.runner, before, &dir)?.0)
        } else {
            None
        };
        let look = look(&pack, theme.as_ref(), s.mood.as_ref())?;
        Ok(Drawn { pack, look })
    }

    fn room_scale(&mut self) -> u32 {
        let answer = self.runner.run("hyprctl", &["-j", "monitors"]).unwrap_or_default();
        let list: serde_json::Value = serde_json::from_str(&answer).unwrap_or_default();
        let widest = list.as_array().into_iter().flatten().filter_map(|m| Some(m["width"].as_u64()?.max(m["height"].as_u64()?))).max();
        build::room_scale(widest.unwrap_or(1920).min(20_000) as u32)
    }

    /// Writes the theme folder for `drawn` into `dir`, and has Omarchy look it over.
    pub fn write(&mut self, dir: &Path, drawn: &Drawn) -> Result<(), String> {
        let scale = self.room_scale();
        build::write(dir, &drawn.pack, &drawn.look, scale)?;
        std::fs::write(dir.join(MARKER), "made by eggentic-theme skin\n").map_err(|e| format!("{}: {e}", dir.display()))
    }

    fn check(&mut self, dir: &Path) -> Result<(), String> {
        const UPDATE: &str = "Omarchy has to be updated first (its normal update), nothing was changed";
        self.runner.run("pacman", &["-Q", "omarchy-hyprland-titlebars"]).map_err(|_| format!("the title strips (omarchy-hyprland-titlebars) are missing: {UPDATE}"))?;
        let arg = dir.to_string_lossy().into_owned();
        // It tells its complaints on stderr and ends well all the same.
        let said = self.runner.run("sh", &["-c", "omarchy-theme-unpack --check \"$1\" dark 2>&1", "sh", &arg]).map_err(|e| format!("Omarchy can't check a skin ({e}): {UPDATE}"))?;
        match said.trim() {
            "" => Ok(()),
            s => Err(format!("Omarchy doesn't take the skin ({}): {UPDATE}", s.lines().take(3).collect::<Vec<_>>().join("; "))),
        }
    }

    /// Goes from `old` to `want`, and leaves everything as it was when that fails.
    pub fn change(&mut self, old: State, want: State) -> Result<Vec<String>, String> {
        match self.shows(&want) {
            Some(name) => self.dress(old, want, &name),
            None if old.before.is_some() || old.changing => self.undress(old),
            None => Ok(vec!["nothing was on; nothing was changed".into()]),
        }
    }

    fn dress(&mut self, old: State, mut want: State, name: &str) -> Result<Vec<String>, String> {
        let before = match &old.before {
            Some(b) => b.clone(),
            None => {
                let theme = self.places.current_theme()?;
                if theme == SKIN_THEME {
                    // The state file is lost, and with it the way back.
                    Before { theme: self.some_theme()?, mood_look: None }
                } else {
                    let mood_look = if theme == MOOD_THEME { std::fs::read_to_string(self.mood_file()).ok() } else { None };
                    Before { theme, mood_look }
                }
            }
        };
        let theme = self.theme();
        if theme.exists() && !theme.join(MARKER).is_file() {
            return Err(format!("{} is there and is not Eggentic's; nothing was changed", theme.display()));
        }
        let drawn = self.draw(name, &want, &before.theme)?;
        let new = self.beside("new");
        gone(&new)?;
        let ready = self.write(&new, &drawn).and_then(|_| self.check(&new));
        if let Err(e) = ready {
            gone(&new)?;
            return Err(e);
        }
        let known = settings_errors(self.runner).unwrap_or_default();

        // From here on the desktop changes.
        let aside = self.beside("old");
        if aside.exists() {
            if theme.exists() { gone(&aside)? } else { std::fs::rename(&aside, &theme).map_err(|e| format!("{}: {e}", theme.display()))? }
        }
        (want.before, want.changing) = (Some(before.clone()), true);
        want.write(&self.state_file())?;
        if let Err(e) = self.put_on(&new, &drawn, &before, old.before.is_none(), &known) {
            let back = self.back(&old, &before);
            return Err(match back {
                Ok(()) => format!("{e}; everything was put back"),
                Err(b) => format!("{e}; and putting everything back failed too ({b}): `eggentic-theme skin off` tries again"),
            });
        }
        want.changing = false;
        want.write(&self.state_file())?;
        gone(&aside)?;
        let mut done = vec![format!("{} is on", drawn.pack.title)];
        if let Some(m) = want.mode.as_ref().filter(|m| *m != name) {
            done.push(format!("the mode {m} has no look of its own yet"));
        }
        Ok(done)
    }

    fn put_on(&mut self, new: &Path, drawn: &Drawn, before: &Before, first: bool, known: &str) -> Result<(), String> {
        let (theme, aside) = (self.theme(), self.beside("old"));
        let io = |e: std::io::Error| format!("{}: {e}", theme.display());
        std::fs::create_dir_all(&self.places.themes).map_err(io)?;
        if theme.exists() {
            std::fs::rename(&theme, &aside).map_err(io)?;
        }
        std::fs::rename(new, &theme).map_err(io)?;
        gone(&self.places.toggles.join(OLD_SKIN_FILE))?;
        put(&self.skin_file(), &skin_lua())?;
        if first && before.mood_look.is_some() {
            gone(&self.mood_file())?;
        }
        self.runner.run("omarchy-theme-set", &[SKIN_THEME])?;
        let errors = new_errors(known, &reload(self.runner)?);
        if !errors.is_empty() {
            return Err(format!("Hyprland didn't take the skin's settings ({})", errors));
        }
        put(&self.now_file(), &now(drawn, &theme)?)
    }

    /// After a step failed: the look from before the change.
    fn back(&mut self, old: &State, before: &Before) -> Result<(), String> {
        let (theme, aside) = (self.theme(), self.beside("old"));
        gone(&self.beside("new"))?;
        let was_on = old.before.is_some() && !old.changing;
        if aside.exists() {
            gone(&theme)?;
            std::fs::rename(&aside, &theme).map_err(|e| format!("{}: {e}", theme.display()))?;
        }
        if was_on {
            self.runner.run("omarchy-theme-set", &[SKIN_THEME])?;
            reload(self.runner)?;
            return old.write(&self.state_file());
        }
        self.take_off(old, before)
    }

    fn take_off(&mut self, old: &State, before: &Before) -> Result<(), String> {
        gone(&self.skin_file())?;
        gone(&self.places.toggles.join(OLD_SKIN_FILE))?;
        match &before.mood_look {
            Some(text) => put(&self.mood_file(), text)?,
            None if old.mood.is_some() => gone(&self.mood_file())?,
            None => {}
        }
        self.runner.run("omarchy-theme-set", &[&before.theme])?;
        self.tidy()?;
        let _ = reload(self.runner);
        Ok(())
    }

    /// Everything of the skin that is left once another theme is on. The state goes last.
    fn tidy(&mut self) -> Result<(), String> {
        gone(&self.now_file())?; // first, so the panel never looks for pictures that are gone
        if self.theme().join(MARKER).is_file() {
            gone(&self.theme())?;
        }
        for p in [self.beside("new"), self.beside("old"), self.skin_file(), self.places.toggles.join(OLD_SKIN_FILE), self.state_file()] {
            gone(&p)?;
        }
        Ok(())
    }

    /// Back to the desktop from before.
    pub fn undress(&mut self, old: State) -> Result<Vec<String>, String> {
        let mut done = Vec::new();
        let mut before = match old.before.clone() {
            Some(b) => b,
            None => Before { theme: self.some_theme()?, mood_look: None },
        };
        if !self.is_there(&before.theme) {
            done.push(format!("the theme {} from before is not there any more", before.theme));
            before = Before { theme: self.some_theme()?, mood_look: None };
        }
        // Whatever cuts this off, the next command goes on with it.
        State { before: Some(before.clone()), mood: old.mood.clone(), changing: true, ..State::default() }.write(&self.state_file())?;
        self.take_off(&old, &before)?;
        done.push(format!("the skin is off, and the theme {} is back", before.theme));
        Ok(done)
    }

    /// Does Omarchy have a theme of this name? Any folder counts, as it does there: some old themes
    /// have none of the files with colours that we know.
    fn is_there(&self, theme: &str) -> bool {
        !theme.contains('/') && !theme.starts_with('.') && std::iter::once(&self.places.themes).chain(&self.places.builtin_themes).any(|d| d.join(theme).is_dir())
    }

    /// The person picked the theme `theme` in Omarchy. It stays, and the skin's things go. Omarchy
    /// can call its hook late, when a skin is on again: what is on now counts.
    pub fn left(&mut self, theme: &str) -> Result<Vec<String>, String> {
        let now = self.places.current_theme();
        let theme = now.as_deref().unwrap_or(theme);
        let s = State::read(&self.state_file()).unwrap_or(State { changing: true, ..State::default() });
        if theme == SKIN_THEME || (s.before.is_none() && !s.changing) {
            return Ok(vec!["nothing to tidy up".into()]);
        }
        if theme != MOOD_THEME && s.mood.is_some() {
            gone(&self.mood_file())?;
        }
        self.tidy()?;
        let _ = reload(self.runner);
        Ok(vec![format!("the theme {theme} was picked, so the skin is off")])
    }

    /// A theme to go back to when the remembered one is gone.
    fn some_theme(&self) -> Result<String, String> {
        let mut all: Vec<String> = self.places.builtin_themes.iter().filter_map(|d| std::fs::read_dir(d).ok()).flatten().flatten().filter_map(|e| e.file_name().into_string().ok()).filter(|n| self.places.theme_dir(n).is_ok()).collect();
        all.sort();
        let usual = all.iter().find(|n| *n == "tokyo-night").or(all.first());
        usual.cloned().ok_or_else(|| "I don't know which theme was on before; pick one in Omarchy's menu, and the skin is gone".into())
    }
}

/// What the panel reads: the colours, the words and the drawings of what is on.
fn now(d: &Drawn, theme: &Path) -> Result<String, String> {
    let (p, l) = (&d.pack, &d.look);
    let (card, needs) = build::cards(p, l);
    let mut files = Vec::new();
    for (name, img) in [("card", card), ("card-needs", needs)] {
        // Named by what is in it, because the shell keeps a picture by its name.
        let sum = img.as_raw().iter().fold(0xcbf2_9ce4_8422_2325_u64, |h, b| (h ^ u64::from(*b)).wrapping_mul(0x100_0000_01b3));
        let file = theme.join("art").join(format!("{name}-{sum:016x}.png"));
        img.save(&file).map_err(|e| format!("{}: {e}", file.display()))?;
        files.push(file);
    }
    let creatures: serde_json::Map<String, serde_json::Value> =
        p.creatures.iter().map(|(n, s)| (n.clone(), s.iter().map(|(k, (f, _))| (k.clone(), json!(p.dir.join(f)))).collect::<serde_json::Map<_, _>>().into())).collect();
    let v = json!({
        "format": 1,
        "skin": p.name,
        "title": p.title,
        "colors": {
            "panel": l.panel.hex(), "text": l.panel_text.hex(), "muted": l.panel_muted.hex(), "accent": l.panel_accent.hex(),
            "edge": l.panel_edge.hex(), "needs": l.needs.hex(), "needs_text": l.needs_text.hex(),
        },
        "font": { "file": p.dir.join(&p.font.file), "family": p.font.family, "size": p.font.size },
        "card": { "file": files[0], "needs_file": files[1], "corner": build::CARD },
        "lines": p.lines,
        "creature_lines": p.creature_lines,
        "sleep_rows": p.sleep_rows,
        "creatures": creatures,
    });
    Ok(serde_json::to_string_pretty(&v).map_err(|e| e.to_string())? + "\n")
}
