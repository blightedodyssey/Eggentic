//! Puts a mood on the desktop, and takes it off again. Three things change and nothing else:
//!
//! - the theme folder `eggentic-mood` (Eggentic's own, never one of the person's), set with
//!   `omarchy-theme-set`;
//! - one Hyprland file of Eggentic's own, `eggentic-mood.lua`, in the folder Omarchy loads after
//!   the person's settings (gaps, border and whether windows animate), then a reload;
//! - with `tiles` other than `keep`, the layout of the workspace that has the keyboard.
//!
//! None of these closes a window or stops a program; [`FORBIDDEN`] is checked in the tests.

use std::path::{Path, PathBuf};

use crate::env::Env;
use crate::omarchy::{colors_toml, hyprland_conf, Palette};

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

/// Runs the programs for real. Each is short: `hyprctl` and `omarchy-theme-set` answer and end.
pub struct SystemRunner;

impl Runner for SystemRunner {
    fn run(&mut self, program: &str, args: &[&str]) -> Result<String, String> {
        let out = std::process::Command::new(program).args(args).output().map_err(|e| format!("{program}: {e}"))?;
        let text = String::from_utf8_lossy(&out.stdout).into_owned();
        if !out.status.success() {
            return Err(format!("{program} {}: {} {}", args.join(" "), out.status, String::from_utf8_lossy(&out.stderr).trim()));
        }
        Ok(text)
    }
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
        Ok(Places {
            themes: config.join("omarchy/themes"),
            builtin_themes: builtin,
            current_name: vec![state.join("omarchy/current/theme.name"), config.join("omarchy/current/theme.name")],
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

    /// A theme folder by name, or a folder given as a path.
    pub fn theme_dir(&self, name: &str) -> Result<PathBuf, String> {
        let as_path = Path::new(name);
        if as_path.is_absolute() && as_path.join("colors.toml").is_file() {
            return Ok(as_path.to_path_buf());
        }
        if name.contains('/') || name.starts_with('.') {
            return Err(format!("{name:?} is not a theme name"));
        }
        std::iter::once(&self.themes)
            .chain(&self.builtin_themes)
            .map(|r| r.join(name))
            .find(|d| d.join("colors.toml").is_file())
            .ok_or_else(|| format!("no theme folder with a colors.toml for {name:?}"))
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

/// Writes the mood's theme folder: its colours, square corners, and links to the base theme's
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
fn reload(r: &mut dyn Runner) -> Result<String, String> {
    let out = r.run("hyprctl", &["--batch", "reload ; configerrors"])?;
    Ok(out.lines().map(str::trim).filter(|l| !l.is_empty() && *l != "ok").collect::<Vec<_>>().join("; "))
}

/// Writes the look file and reloads. If Hyprland doesn't take it, the file that was there before
/// comes back (or none), and the reason is the error.
fn put_look(places: &Places, r: &mut dyn Runner, text: Option<&str>) -> Result<(), String> {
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
    set(text)?;
    let errors = reload(r)?;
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
    r.run("omarchy-theme-set", &[MOOD_THEME])?;
    done.push(format!("theme set to {MOOD_THEME}"));
    Ok(done)
}

/// Back to the theme from before the mood, and the mood's Hyprland file taken away.
pub fn off(places: &Places, r: &mut dyn Runner, base: &str) -> Result<Vec<String>, String> {
    put_look(places, r, None)?;
    r.run("omarchy-theme-set", &[base])?;
    Ok(vec![format!("{LOOK_FILE} taken away"), format!("theme set back to {base}")])
}
