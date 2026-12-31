//! The moods that were used: the last one (for the key that brings it back) and the ones that got
//! a name (which then work without an agent). Plain JSON in `~/.local/state/eggentic/moods/`.
//!
//! `last.json` is also where other parts of Eggentic read the mood from, the egg (job 5) its
//! `values.creatures` for one.

use std::path::{Path, PathBuf};

use serde_json::{json, Value};

use super::values::Mood;

#[derive(Debug, Clone, PartialEq)]
pub struct Record {
    /// The words the mood was described with (empty when the values came from a file).
    pub text: String,
    pub mood: Mood,
    /// The theme the colours were made from; `mood off` goes back to it.
    pub base: String,
    /// The name it was saved under, if any.
    pub name: Option<String>,
}

impl Record {
    fn to_json(&self) -> Value {
        json!({ "text": self.text, "values": self.mood.to_json(), "base": self.base, "name": self.name })
    }

    fn from_json(v: &Value) -> Result<Record, String> {
        Ok(Record {
            text: v["text"].as_str().unwrap_or("").to_string(),
            mood: Mood::from_json(&v["values"])?,
            base: v["base"].as_str().filter(|b| !b.is_empty()).ok_or("no base theme")?.to_string(),
            name: v["name"].as_str().map(str::to_string),
        })
    }
}

/// A mood name: 1 to 32 of a-z, 0-9 and dashes, as typed in lower case.
pub fn name(s: &str) -> Result<String, String> {
    let n = s.trim().to_lowercase().replace([' ', '_'], "-");
    if n.is_empty() || n.len() > 32 || !n.chars().all(|c| c.is_ascii_lowercase() || c.is_ascii_digit() || c == '-') || n.starts_with('-') {
        return Err(format!("{s:?} can't be a mood name: use up to 32 letters, digits and dashes"));
    }
    Ok(n)
}

pub struct Store {
    pub dir: PathBuf,
}

impl Store {
    fn named_dir(&self) -> PathBuf {
        self.dir.join("named")
    }

    fn read(path: &Path) -> Result<Record, String> {
        let text = std::fs::read_to_string(path).map_err(|e| format!("{}: {e}", path.display()))?;
        let v: Value = serde_json::from_str(&text).map_err(|e| format!("{}: {e}", path.display()))?;
        Record::from_json(&v).map_err(|e| format!("{}: {e}", path.display()))
    }

    fn write(path: &Path, r: &Record) -> Result<(), String> {
        if let Some(d) = path.parent() {
            std::fs::create_dir_all(d).map_err(|e| format!("{}: {e}", d.display()))?;
        }
        let tmp = path.with_extension("json.new");
        let text = serde_json::to_string_pretty(&r.to_json()).map_err(|e| e.to_string())? + "\n";
        std::fs::write(&tmp, text).and_then(|_| std::fs::rename(&tmp, path)).map_err(|e| format!("{}: {e}", path.display()))
    }

    pub fn last(&self) -> Result<Record, String> {
        let p = self.dir.join("last.json");
        if !p.is_file() {
            return Err("there is no last mood yet".into());
        }
        Self::read(&p)
    }

    pub fn set_last(&self, r: &Record) -> Result<(), String> {
        Self::write(&self.dir.join("last.json"), r)
    }

    /// Gives the last mood a name. An existing name is only replaced with `force`.
    pub fn save(&self, n: &str, force: bool) -> Result<Record, String> {
        let n = name(n)?;
        let mut r = self.last()?;
        let p = self.named_dir().join(format!("{n}.json"));
        if p.exists() && !force {
            return Err(format!("there is already a mood called {n} (use --force to replace it)"));
        }
        r.name = Some(n);
        Self::write(&p, &r)?;
        self.set_last(&r)?;
        Ok(r)
    }

    pub fn named(&self, n: &str) -> Result<Record, String> {
        let n = name(n)?;
        let p = self.named_dir().join(format!("{n}.json"));
        if !p.is_file() {
            return Err(format!("there is no mood called {n}; `eggentic-theme mood list` shows them"));
        }
        Self::read(&p)
    }

    pub fn list(&self) -> Vec<String> {
        let mut out: Vec<String> = std::fs::read_dir(self.named_dir())
            .map(|d| d.flatten().filter_map(|e| e.file_name().to_str()?.strip_suffix(".json").map(str::to_string)).collect())
            .unwrap_or_default();
        out.sort();
        out
    }

    pub fn forget(&self, n: &str) -> Result<String, String> {
        let n = name(n)?;
        let p = self.named_dir().join(format!("{n}.json"));
        std::fs::remove_file(&p).map_err(|_| format!("there is no mood called {n}"))?;
        Ok(n)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn names_are_plain() {
        assert_eq!(name("Sunday Focus").unwrap(), "sunday-focus");
        for bad in ["", "../x", "a/b", "-x", &"x".repeat(33), "café"] {
            assert!(name(bad).is_err(), "{bad:?}");
        }
    }
}
