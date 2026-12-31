//! What a skin has to remember, in `~/.local/state/eggentic/skin/state.json`: the desktop from
//! before, the skin that was chosen, and the mode over it. The file is there only while a skin or
//! a mode dresses the desktop, or a change was cut off halfway (`changing`).

use std::path::Path;

use serde_json::{json, Value};

use crate::mood::values::Colors;

const FORMAT: u64 = 1;

/// The desktop from before Eggentic dressed it.
#[derive(Debug, Clone, PartialEq)]
pub struct Before {
    pub theme: String,
    /// The Hyprland file of a mood that was on, which has to come back with its theme.
    pub mood_look: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Default)]
pub struct State {
    pub before: Option<Before>,
    pub skin: Option<String>,
    /// The skin takes the colours of the theme from before.
    pub theme_colors: bool,
    /// The colours of a mood that was put on over the skin.
    pub mood: Option<Colors>,
    pub mode: Option<String>,
    pub changing: bool,
}

impl State {
    pub fn read(file: &Path) -> Result<State, String> {
        let text = match std::fs::read_to_string(file) {
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Ok(State::default()),
            t => t.map_err(|e| format!("{}: {e}", file.display()))?,
        };
        let v: Value = serde_json::from_str(&text).map_err(|e| format!("{}: {e}", file.display()))?;
        if v["format"] != FORMAT {
            return Err(format!("{} is from another version of Eggentic", file.display()));
        }
        let word = |v: &Value| v.as_str().map(str::to_string);
        let num = |v: &Value| v.as_f64();
        let m = &v["mood"];
        let mood = match (num(&m["saturation"]), num(&m["contrast"]), num(&m["background_lightness"]), num(&m["text_lightness_max"])) {
            (Some(saturation), Some(contrast), Some(background_lightness), Some(text_lightness_max)) => Some(Colors { saturation, contrast, background_lightness, text_lightness_max }),
            _ => None,
        };
        Ok(State {
            before: word(&v["before"]["theme"]).map(|theme| Before { theme, mood_look: word(&v["before"]["mood_look"]) }),
            skin: word(&v["skin"]),
            theme_colors: v["colors"] == "theme",
            mood,
            mode: word(&v["mode"]),
            changing: v["changing"] == true,
        })
    }

    pub fn write(&self, file: &Path) -> Result<(), String> {
        let v = json!({
            "format": FORMAT,
            "before": self.before.as_ref().map(|b| json!({ "theme": b.theme, "mood_look": b.mood_look })),
            "skin": self.skin,
            "colors": if self.theme_colors { "theme" } else { "own" },
            "mood": self.mood.as_ref().map(|m| json!({
                "saturation": m.saturation, "contrast": m.contrast,
                "background_lightness": m.background_lightness, "text_lightness_max": m.text_lightness_max,
            })),
            "mode": self.mode,
            "changing": self.changing,
        });
        put(file, &(serde_json::to_string_pretty(&v).map_err(|e| e.to_string())? + "\n"))
    }
}

/// Writes a file beside its place and moves it there, so nobody reads half of it.
pub fn put(file: &Path, text: &str) -> Result<(), String> {
    let new = file.with_extension("new");
    let io = |e: std::io::Error| format!("{}: {e}", file.display());
    std::fs::create_dir_all(file.parent().unwrap_or(Path::new("/"))).map_err(io)?;
    std::fs::write(&new, text).and_then(|_| std::fs::rename(&new, file)).map_err(io)
}

/// Takes a file or a folder away; one that isn't there is fine.
pub fn gone(p: &Path) -> Result<(), String> {
    let r = if p.is_dir() && !p.is_symlink() { std::fs::remove_dir_all(p) } else { std::fs::remove_file(p) };
    match r {
        Err(e) if e.kind() != std::io::ErrorKind::NotFound => Err(format!("{}: {e}", p.display())),
        _ => Ok(()),
    }
}
