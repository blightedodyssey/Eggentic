//! Puts a mood on the desktop, and takes it off again. Three things change and nothing else:
//!
//! - the theme folder `eggentic-mood` (Eggentic's own, never one of the person's), set with
//!   `omarchy-theme-set`;
//! - one Hyprland file of Eggentic's own, `eggentic-mood.lua`, in the folder Omarchy loads after
//!   the person's settings (gaps, border and whether windows animate), then a reload;
//! - with `tiles` other than `keep`, the layout of the workspace that has the keyboard.
//!
//! None of these closes a window or stops a program; [`FORBIDDEN`] is checked in the tests.

use std::io::Read;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::sync::mpsc::{channel, Receiver};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use crate::env::Env;
use crate::omarchy::{colors_toml, hyprland_conf, hyprland_lua, Palette};
use crate::omarchy_colors::palette_from_toml;

use super::values::Mood;

pub const MOOD_THEME: &str = "eggentic-mood";
pub const LOOK_FILE: &str = "eggentic-mood.lua";
/// Marks the theme folder as Eggentic's, so a folder of that name that isn't ours is never touched.
pub const MARKER: &str = ".eggentic-mood";
/// Words no command of a mood may contain.
pub const FORBIDDEN: [&str; 8] = ["kill", "close", "exit", "quit", "stop", "pkill", "systemctl", "rm "];

pub trait Runner {
    fn run(&mut self, program: &str, args: &[&str]) -> Result<String, String>;
}

/// Runs the programs for real. Each is short: `hyprctl` and `omarchy-theme-set` answer and end. One
/// that hangs is ended after [`LIMIT`], so it can't hold up everything after it.
pub struct SystemRunner;

/// Far more than any of them takes on a slow computer.
const LIMIT: Duration = Duration::from_secs(45);

impl Runner for SystemRunner {
    fn run(&mut self, program: &str, args: &[&str]) -> Result<String, String> {
        run_within(LIMIT, program, args)
    }
}

fn run_within(limit: Duration, program: &str, args: &[&str]) -> Result<String, String> {
    let mut child = Command::new(program)
        .args(args)
        .env(crate::skin::desktop::BUSY, "1")
        // Setting the theme that is on again would move on to its next wallpaper.
        .env("OMARCHY_THEME_KEEP_BACKGROUND", "1")
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .map_err(|e| format!("{program}: {e}"))?;
    let (out, err) = (collect(child.stdout.take()), collect(child.stderr.take()));
    let end = Instant::now() + limit;
    let status = loop {
        if let Some(s) = child.try_wait().map_err(|e| format!("{program}: {e}"))? {
            break s;
        }
        if Instant::now() >= end {
            let _ = child.kill();
            let _ = child.wait();
            return Err(format!("{program} {} didn't end within {} seconds", args.join(" "), limit.as_secs()));
        }
        std::thread::sleep(Duration::from_millis(5));
    };
    let text = said(&out);
    if !status.success() {
        return Err(format!("{program} {}: {status} {}", args.join(" "), said(&err).trim()));
    }
    Ok(text)
}

type Heard = (Arc<Mutex<Vec<u8>>>, Receiver<()>);

/// Reads along while the program runs, so a full pipe never stops it.
fn collect(from: Option<impl Read + Send + 'static>) -> Heard {
    let all = Arc::new(Mutex::new(Vec::new()));
    let (done, wait) = channel();
    let to = all.clone();
    std::thread::spawn(move || {
        let (mut from, mut buf) = (from, [0u8; 8192]);
        while let Some(n) = from.as_mut().and_then(|f| f.read(&mut buf).ok()).filter(|n| *n > 0) {
            if let Ok(mut all) = to.lock() {
                all.extend_from_slice(&buf[..n]);
            }
        }
        let _ = done.send(());
    });
    (all, wait)
}

/// What the program said. Something it left running can hold the pipe open, and isn't waited for.
fn said((all, wait): &Heard) -> String {
    let _ = wait.recv_timeout(Duration::from_secs(1));
    all.lock().map(|a| String::from_utf8_lossy(&a).into_owned()).unwrap_or_default()
}

/// Where things are, from the environment.
#[derive(Debug, Clone)]
pub struct Places {
    /// `~/.config/omarchy/themes`: where the mood's theme folder goes, and the person's themes.
    pub themes: PathBuf,
    /// Omarchy's own themes, looked in after the person's.
    pub builtin_themes: Vec<PathBuf>,
    /// The files that may name the current theme, first found wins.
    pub current_name: Vec<PathBuf>,
    /// The folders that may hold the current theme as Omarchy staged it, first found wins:
    /// `~/.local/state/omarchy/current/theme` (quattro), `~/.config/omarchy/current/theme` (3.x).
    pub current_dir: Vec<PathBuf>,
    /// `~/.local/state/omarchy/toggles/hypr`.
    pub toggles: PathBuf,
    /// `~/.local/state/eggentic/moods`.
    pub moods: PathBuf,
}

impl Places {
    pub fn from_env(env: &Env) -> Result<Places, String> {
        let home = env.home.clone().ok_or("HOME is not set")?;
        let config = env.config_home.clone().unwrap_or_else(|| home.join(".config"));
        let state = env.state_home.clone().unwrap_or_else(|| home.join(".local/state"));
        let mut builtin = Vec::new();
        if let Some(o) = &env.omarchy_path {
            builtin.push(o.join("themes"));
        }
        builtin.push(home.join(".local/share/omarchy/themes"));
        builtin.push(env.packaged_themes.clone().unwrap_or_else(|| PathBuf::from("/usr/share/omarchy/themes")));
        Ok(Places {
            themes: config.join("omarchy/themes"),
            builtin_themes: builtin,
            current_name: vec![state.join("omarchy/current/theme.name"), config.join("omarchy/current/theme.name")],
            current_dir: vec![state.join("omarchy/current/theme"), config.join("omarchy/current/theme")],
            toggles: state.join("omarchy/toggles/hypr"),
            moods: state.join("eggentic/moods"),
        })
    }

    /// The name of the theme that is on now.
    pub fn current_theme(&self) -> Result<String, String> {
        for f in &self.current_name {
            if let Ok(s) = std::fs::read_to_string(f) {
                let n = s.trim();
                if !n.is_empty() {
                    return Ok(n.to_string());
                }
            }
        }
        Err(format!("no theme name in {}", self.current_name.iter().map(|p| p.display().to_string()).collect::<Vec<_>>().join(" or ")))
    }

    /// A theme folder by name, or a folder given as a path: the first with a `colors.toml` or a
    /// `theme.toml` (Omarchy quattro's themes can have only that).
    pub fn theme_dir(&self, name: &str) -> Result<PathBuf, String> {
        let has_colors = |d: &Path| d.join("colors.toml").is_file() || d.join("theme.toml").is_file();
        let as_path = Path::new(name);
        if as_path.is_absolute() && has_colors(as_path) {
            return Ok(as_path.to_path_buf());
        }
        if name.contains('/') || name.starts_with('.') {
            return Err(format!("{name:?} is not a theme name"));
        }
        std::iter::once(&self.themes)
            .chain(&self.builtin_themes)
            .map(|r| r.join(name))
            .find(|d| has_colors(d))
            .ok_or_else(|| format!("no theme folder with a colors.toml or theme.toml for {name:?}"))
    }

    /// The colours of the theme `name` (in `dir`), as Omarchy shows them, and where they were
    /// read. For the theme that is on, that is the `colors.toml` Omarchy staged for it, which is
    /// what `omarchy-theme-color --all` reads (from a `theme.toml` too, and with the person's own
    /// files over the theme's). For another theme: its `theme.toml` through Omarchy's own
    /// `omarchy-theme-unpack --colors` when it has one (on quattro that wins over a `colors.toml`
    /// beside it), else its `colors.toml`. Either kind is read the way Omarchy reads it
    /// ([`omarchy_colors`](crate::omarchy_colors)).
    pub fn base_palette(&self, r: &mut dyn Runner, name: &str, dir: &Path) -> Result<(Palette, String), String> {
        let read = |d: &Path| -> Result<(Palette, String), String> {
            let f = d.join("colors.toml");
            let text = std::fs::read_to_string(&f).map_err(|e| format!("{}: {e}", f.display()))?;
            let p = palette_from_toml(&text, d.join("light.mode").is_file()).map_err(|e| format!("{}: {e}", f.display()))?;
            Ok((p, f.display().to_string()))
        };
        if self.current_theme().ok().as_deref() == Some(name) {
            if let Some(d) = self.current_dir.iter().find(|d| d.join("colors.toml").is_file()) {
                return read(d);
            }
        }
        let toml = dir.join("theme.toml");
        if toml.is_file() {
            let arg = toml.to_string_lossy().into_owned();
            match r.run("omarchy-theme-unpack", &["--colors", &arg]) {
                Ok(text) => {
                    let p = palette_from_toml(&text, false).map_err(|e| format!("{} (through omarchy-theme-unpack): {e}", toml.display()))?;
                    return Ok((p, format!("{} (through omarchy-theme-unpack)", toml.display())));
                }
                Err(e) if !dir.join("colors.toml").is_file() => {
                    return Err(format!("{} has only a theme.toml, and Omarchy's omarchy-theme-unpack couldn't read it: {e}", dir.display()));
                }
                Err(_) => {}
            }
        }
        read(dir)
    }
}

/// The Hyprland file of a mood. Omarchy's own animations stay unless the mood is `still`.
pub fn look_lua(m: &Mood) -> String {
    let s = &m.spacing;
    let anim = if m.movement == "still" { "\n  animations = { enabled = false }," } else { "" };
    format!(
        "-- Eggentic's mood. `eggentic-theme mood` writes this file and `eggentic-theme mood off`\n\
         -- takes it away. Omarchy loads every file in this folder after your own settings.\n\
         hl.config({{\n  general = {{ gaps_in = {}, gaps_out = {}, border_size = {} }},{anim}\n}})\n",
        s.gaps_in, s.gaps_out, s.border_size
    )
}

/// Writes the mood's theme folder: its colours (both kinds), square corners (`hyprland.lua` for
/// quattro, `hyprland.conf` for 3.x), and links to the base theme's
/// wallpapers and preview so nothing large is copied.
pub fn write_theme(places: &Places, base_dir: &Path, p: &Palette) -> Result<PathBuf, String> {
    let dir = places.themes.join(MOOD_THEME);
    let io = |p: &Path, e: std::io::Error| format!("{}: {e}", p.display());
    if dir.exists() && !dir.join(MARKER).is_file() {
        return Err(format!("{} is there and is not Eggentic's; nothing was changed", dir.display()));
    }
    let bg = dir.join("backgrounds");
    std::fs::create_dir_all(&bg).map_err(|e| io(&bg, e))?;
    std::fs::write(dir.join(MARKER), "made by eggentic-theme mood\n").map_err(|e| io(&dir, e))?;
    std::fs::write(dir.join("colors.toml"), colors_toml(p)).map_err(|e| io(&dir, e))?;
    std::fs::write(dir.join("hyprland.lua"), hyprland_lua(p)).map_err(|e| io(&dir, e))?;
    std::fs::write(dir.join("hyprland.conf"), hyprland_conf(p)).map_err(|e| io(&dir, e))?;
    for entry in std::fs::read_dir(&bg).map_err(|e| io(&bg, e))?.flatten() {
        if entry.file_type().map(|t| t.is_symlink()).unwrap_or(false) {
            let _ = std::fs::remove_file(entry.path());
        }
    }
    if let Ok(list) = std::fs::read_dir(base_dir.join("backgrounds")) {
        for entry in list.flatten() {
            link(&entry.path(), &bg.join(entry.file_name()))?;
        }
    }
    let preview = dir.join("preview.png");
    if preview.is_symlink() {
        let _ = std::fs::remove_file(&preview);
    }
    if base_dir.join("preview.png").is_file() && !preview.exists() {
        link(&base_dir.join("preview.png"), &preview)?;
    }
    Ok(dir)
}

fn link(from: &Path, to: &Path) -> Result<(), String> {
    #[cfg(unix)]
    return std::os::unix::fs::symlink(from, to).map_err(|e| format!("{}: {e}", to.display()));
    #[cfg(not(unix))]
    return std::fs::copy(from, to).map(|_| ()).map_err(|e| format!("{}: {e}", to.display()));
}

/// Reloads Hyprland and returns its complaints about the settings, if any.
pub fn reload(r: &mut dyn Runner) -> Result<String, String> {
    Ok(complaints(&r.run("hyprctl", &["--batch", "reload ; configerrors"])?))
}

/// Hyprland's complaints about the settings that are on now.
pub fn settings_errors(r: &mut dyn Runner) -> Result<String, String> {
    Ok(complaints(&r.run("hyprctl", &["configerrors"])?))
}

/// The complaints in `now` that weren't there before, in `known`: the person's own stay theirs.
pub fn new_errors(known: &str, now: &str) -> String {
    now.split("; ").filter(|l| !l.is_empty() && !known.split("; ").any(|k| k == *l)).collect::<Vec<_>>().join("; ")
}

fn complaints(said: &str) -> String {
    said.lines().map(str::trim).filter(|l| !l.is_empty() && *l != "ok").collect::<Vec<_>>().join("; ")
}

/// Writes the look file and reloads. If Hyprland doesn't take it, the file that was there before
/// comes back (or none), and the reason is the error.
pub fn put_look(places: &Places, r: &mut dyn Runner, text: Option<&str>) -> Result<(), String> {
    let file = places.toggles.join(LOOK_FILE);
    let before = std::fs::read_to_string(&file).ok();
    let set = |t: Option<&str>| -> Result<(), String> {
        match t {
            Some(t) => {
                std::fs::create_dir_all(&places.toggles).map_err(|e| format!("{}: {e}", places.toggles.display()))?;
                let tmp = file.with_extension("lua.new");
                std::fs::write(&tmp, t).and_then(|_| std::fs::rename(&tmp, &file)).map_err(|e| format!("{}: {e}", file.display()))
            }
            None => match std::fs::remove_file(&file) {
                Err(e) if e.kind() != std::io::ErrorKind::NotFound => Err(format!("{}: {e}", file.display())),
                _ => Ok(()),
            },
        }
    };
    let known = settings_errors(r).unwrap_or_default();
    set(text)?;
    let errors = match reload(r) {
        Ok(now) => new_errors(&known, &now),
        Err(e) => e,
    };
    if errors.is_empty() {
        return Ok(());
    }
    set(before.as_deref())?;
    reload(r)?;
    Err(format!("Hyprland didn't take the mood's settings ({errors}); they were taken back"))
}

/// What `apply` did, one line each.
pub fn apply(places: &Places, r: &mut dyn Runner, m: &Mood, base_dir: &Path, palette: &Palette) -> Result<Vec<String>, String> {
    let mut done = Vec::new();
    let dir = write_theme(places, base_dir, palette)?;
    done.push(format!("theme folder {}", dir.display()));
    done.extend(settings(places, r, m)?);
    r.run("omarchy-theme-set", &[MOOD_THEME])?;
    done.push(format!("theme set to {MOOD_THEME}"));
    Ok(done)
}

/// The part of a mood that isn't its colours: spacing, movement and the workspace's layout.
pub fn settings(places: &Places, r: &mut dyn Runner, m: &Mood) -> Result<Vec<String>, String> {
    let mut done = Vec::new();
    put_look(places, r, Some(&look_lua(m)))?;
    done.push(format!("gaps {} / {}, border {}, {}", m.spacing.gaps_in, m.spacing.gaps_out, m.spacing.border_size, if m.movement == "still" { "no animations" } else { "Omarchy's animations" }));
    if m.tiles != "keep" {
        let ws: serde_json::Value = serde_json::from_str(&r.run("hyprctl", &["-j", "activeworkspace"])?).map_err(|e| format!("hyprctl activeworkspace: {e}"))?;
        let id = ws["id"].as_i64().filter(|i| *i >= 1).ok_or("hyprctl gave no workspace number")?;
        let layout = if m.tiles == "tiling" { "dwindle" } else { "scrolling" };
        r.run("hyprctl", &["eval", &format!("o.workspace_mode({{ workspace = \"{id}\", mode = \"{layout}\" }})")])?;
        let _ = r.run("omarchy-shell", &["-q", "omarchy.workspaces", "refresh"]);
        done.push(format!("workspace {id} is {}", m.tiles));
    }
    Ok(done)
}

/// Back to the theme from before the mood, and the mood's Hyprland file taken away.
pub fn off(places: &Places, r: &mut dyn Runner, base: &str) -> Result<Vec<String>, String> {
    put_look(places, r, None)?;
    r.run("omarchy-theme-set", &[base])?;
    Ok(vec![format!("{LOOK_FILE} taken away"), format!("theme set back to {base}")])
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_program_that_hangs_is_ended_and_one_that_leaves_something_running_is_not_waited_for() {
        let start = Instant::now();
        assert!(run_within(Duration::from_millis(200), "sleep", &["20"]).unwrap_err().contains("didn't end"));
        assert_eq!(run_within(LIMIT, "sh", &["-c", "sleep 5 & echo hello"]).unwrap(), "hello\n");
        assert!(run_within(LIMIT, "sh", &["-c", "echo why >&2; exit 3"]).unwrap_err().contains("why"));
        assert_eq!(run_within(LIMIT, "sh", &["-c", "head -c 300000 /dev/zero"]).unwrap().len(), 300_000);
        assert!(start.elapsed() < Duration::from_secs(4));
    }

    #[test]
    fn only_new_complaints_count() {
        assert_eq!(new_errors("line 3: a", "line 3: a; line 9: b"), "line 9: b");
        assert_eq!(new_errors("line 3: a", "line 3: a"), "");
    }
}
