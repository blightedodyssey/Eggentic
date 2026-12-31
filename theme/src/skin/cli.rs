//! `eggentic-theme skin ...`. See `theme/SKINS.md`.

use std::path::{Path, PathBuf};
use std::process::{Command, ExitCode};
use std::time::{Duration, Instant};

use crate::env::Env;
use crate::mood::desktop::Runner;
use crate::mood::values::Colors;

use super::desktop::Desk;
use super::look::look;
use super::pack::{is_name, load};
use super::state::State;
use super::{build, desktop};

pub const USAGE: &str = "usage: eggentic-theme skin NAME [--colors own|theme] [--out DIR]   put a skin on, or only write its theme into DIR\n\
\x20      eggentic-theme skin off               the desktop from before Eggentic, at once\n\
\x20      eggentic-theme skin list              the installed skins, * for the one that is on\n\
\x20      eggentic-theme skin mode NAME | off   dress the desktop for a mode, or go back to the skin\n\
\x20      eggentic-theme skin sync              finish a change that was cut off\n\
\x20      eggentic-theme skin install FOLDER    check a pack and install it\n\
\x20      eggentic-theme skin preview NAME|FOLDER FILE.png   the desktop in a skin as a picture";

/// Set for the second copy of the command that [`in_background`] starts.
const CHILD: &str = "EGGENTIC_SKIN_CHILD";
/// Border-line stops waiting for the desktop after ten seconds and ends the command.
const PATIENCE: Duration = Duration::from_secs(8);
/// How long a command waits for the one before it.
const LOCK_PATIENCE: Duration = Duration::from_secs(60);
/// How long the `theme-set` hook may hold up Omarchy.
const HOOK_PATIENCE: Duration = Duration::from_secs(3);

pub fn run(rest: &[String], env: &Env, runner: &mut dyn Runner) -> Result<String, String> {
    let args: Vec<&str> = rest.iter().map(String::as_str).collect();
    let mut desk = Desk::new(env, runner)?;
    let done = match args.as_slice() {
        [] | ["--help" | "-h"] => return Ok(USAGE.into()),
        ["list"] => return list(&mut desk),
        ["install", from] => {
            let p = desk.shelf.install(Path::new(from))?;
            return Ok(format!("installed {}; put it on with: eggentic-theme skin {}", p.title, p.name));
        }
        ["preview", what, file] => return preview(&desk, what, Path::new(file)),
        ["off"] => {
            let _one = desk.lock(LOCK_PATIENCE)?;
            // A state file that can't be read must not keep the skin on.
            let s = match desk.state() {
                Ok(s) => s,
                Err(_) => State { changing: true, ..State::default() },
            };
            let on = s.before.is_some() || s.changing || desk.places.current_theme().ok().as_deref() == Some(desktop::SKIN_THEME);
            if on { desk.undress(s)? } else { vec!["no skin is on; nothing was changed".into()] }
        }
        ["mode", "off"] => {
            let _one = desk.lock(LOCK_PATIENCE)?;
            let old = desk.state()?;
            if old.mode.is_none() && !old.changing {
                return Ok("no mode dresses the desktop; nothing was changed".into());
            }
            let want = State { mode: None, ..old.clone() };
            desk.change(old, want)?
        }
        ["mode", name] => {
            if !is_name(name) {
                return Err(format!("{name:?} can't be a mode's name"));
            }
            let _one = desk.lock(LOCK_PATIENCE)?;
            let old = desk.state()?;
            let want = State { mode: Some(name.to_string()), ..old.clone() };
            for_mode(&mut desk, old, want)?
        }
        ["sync"] => {
            let _one = desk.lock(LOCK_PATIENCE)?;
            let s = desk.state()?;
            if s.changing { desk.change(s.clone(), s)? } else { vec!["nothing was cut off; nothing was changed".into()] }
        }
        ["left", theme] => {
            let _one = desk.lock(HOOK_PATIENCE)?;
            desk.left(theme)?
        }
        [name, options @ ..] if !name.starts_with('-') => return choose(&mut desk, name, options),
        _ => return Err(USAGE.into()),
    };
    Ok(done.join("\n"))
}

fn choose(desk: &mut Desk, name: &str, options: &[&str]) -> Result<String, String> {
    let (mut colors, mut out) = (None, None);
    let mut it = options.iter();
    while let Some(o) = it.next() {
        match (*o, it.next()) {
            ("--colors", Some(&"own")) => colors = Some(false),
            ("--colors", Some(&"theme")) => colors = Some(true),
            ("--colors", _) => return Err("--colors is own or theme".into()),
            ("--out", Some(d)) => out = Some(PathBuf::from(d)),
            _ => return Err(format!("unknown argument {o}\n{USAGE}")),
        }
    }
    if !desk.shelf.has(name) {
        desk.shelf.load(name)?;
    }
    if let Some(dir) = out {
        if dir.exists() {
            return Err(format!("{} is already there", dir.display()));
        }
        let s = State::read(&desk.state_file())?;
        let before = s.before.as_ref().map_or_else(|| desk.places.current_theme(), |b| Ok(b.theme.clone())).unwrap_or_default();
        let s = State { skin: Some(name.into()), theme_colors: colors.unwrap_or(false), ..State::default() };
        let drawn = desk.draw(name, &s, &before)?;
        desk.write(&dir, &drawn)?;
        return Ok(format!("wrote {}; nothing was changed", dir.display()));
    }
    let _one = desk.lock(LOCK_PATIENCE)?;
    let old = desk.state()?;
    let want = State { skin: Some(name.into()), theme_colors: colors.unwrap_or(false), ..old.clone() };
    let mut done = if old.mode.as_deref().is_some_and(|m| desk.shelf.has(m)) && !old.changing {
        // The mode's look stays in front. The skin comes when the mode ends.
        want.write(&desk.state_file())?;
        vec![format!("{name} comes when the mode ends")]
    } else {
        desk.change(old, want)?
    };
    done.push("back to the desktop from before: eggentic-theme skin off".into());
    Ok(done.join("\n"))
}

/// Dresses the desktop for a mode. Nothing is drawn again when the desktop already looks like that: only the state is new.
fn for_mode(desk: &mut Desk, old: State, want: State) -> Result<Vec<String>, String> {
    let (was, will) = (desk.shows(&old), desk.shows(&want));
    if let Some(name) = will.as_ref().filter(|_| was == will && !old.changing) {
        want.write(&desk.state_file())?;
        let mode = want.mode.unwrap_or_default();
        return Ok(vec![if *name == mode { format!("{name} is on already") } else { format!("the mode {mode} has no look of its own yet, so {name} stays") }]);
    }
    if will.is_none() && was.is_none() && !old.changing {
        return Ok(vec![format!("the mode {} has no look of its own yet; nothing was changed", want.mode.unwrap_or_default())]);
    }
    desk.change(old, want)
}

fn list(desk: &mut Desk) -> Result<String, String> {
    let s = State::read(&desk.state_file()).unwrap_or_default();
    let on = desk.shows(&s).filter(|_| s.before.is_some());
    let names = desk.shelf.names();
    if names.is_empty() {
        return Ok("no skin is installed yet; ./scripts/fit-skins.sh installs Eggentic's own".into());
    }
    let line = |n: &String| match desk.shelf.load(n) {
        Ok(p) => format!("{} {n}  {}", if on.as_ref() == Some(n) { '*' } else { ' ' }, p.title),
        Err(e) => format!("! {n}  {e}"),
    };
    Ok(names.iter().map(line).collect::<Vec<_>>().join("\n"))
}

fn preview(desk: &Desk, what: &str, file: &Path) -> Result<String, String> {
    if file.exists() {
        return Err(format!("{} is already there", file.display()));
    }
    let pack = if desk.shelf.has(what) { desk.shelf.load(what)? } else { load(Path::new(what))? };
    let look = look(&pack, None, None)?;
    build::enlarge(&build::preview(&pack, &look), 3).save_with_format(file, image::ImageFormat::Png).map_err(|e| format!("{}: {e}", file.display()))?;
    Ok(format!("wrote {}", file.display()))
}

/// Is a skin on the desktop now? Then a mood has to go through it.
pub fn is_on(env: &Env, runner: &mut dyn Runner) -> bool {
    Desk::new(env, runner).is_ok_and(|d| d.places.current_theme().ok().as_deref() == Some(desktop::SKIN_THEME))
}

/// The theme under the skin, for a mood that wants to know what it was made from.
pub fn theme_below(env: &Env, runner: &mut dyn Runner) -> Result<String, String> {
    let d = Desk::new(env, runner)?;
    State::read(&d.state_file())?.before.map(|b| b.theme).ok_or_else(|| "the skin doesn't remember the theme from before; `eggentic-theme skin off` first".into())
}

/// Is a mood drawn into the skin?
pub fn has_mood(env: &Env, runner: &mut dyn Runner) -> bool {
    Desk::new(env, runner).is_ok_and(|d| State::read(&d.state_file()).is_ok_and(|s| s.mood.is_some()))
}

/// Puts a mood's colours over the skin that is on, or takes them away.
pub fn set_mood(env: &Env, runner: &mut dyn Runner, mood: Option<Colors>) -> Result<Vec<String>, String> {
    let mut desk = Desk::new(env, runner)?;
    let _one = desk.lock(LOCK_PATIENCE)?;
    let old = desk.state()?;
    let want = State { mood, ..old.clone() };
    desk.change(old, want)
}

/// `skin mode` for Border-line, which ends the command after ten seconds. A second copy does the
/// work in a group of its own, so a slow computer still ends with one whole look and never half of
/// one. Returns nothing when this already is that copy.
pub fn in_background(rest: &[String]) -> Option<ExitCode> {
    if rest.first().map(String::as_str) != Some("mode") || std::env::var_os(CHILD).is_some() {
        return None;
    }
    let mut cmd = Command::new(std::env::current_exe().ok()?);
    cmd.arg("skin").args(rest).env(CHILD, "1");
    #[cfg(unix)]
    std::os::unix::process::CommandExt::process_group(&mut cmd, 0);
    let mut child = cmd.spawn().ok()?;
    let end = Instant::now() + PATIENCE;
    while Instant::now() < end {
        match child.try_wait() {
            Ok(Some(status)) => return Some(if status.success() { ExitCode::SUCCESS } else { ExitCode::FAILURE }),
            Ok(None) => std::thread::sleep(Duration::from_millis(30)),
            Err(_) => return Some(ExitCode::FAILURE),
        }
    }
    Some(ExitCode::SUCCESS) // it goes on by itself
}
