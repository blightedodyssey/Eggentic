//! The environment variables the command reads, as a struct built once in `main` with
//! `Env::from_vars(std::env::vars_os())`, so a test builds the environment it wants without
//! touching the real one.

use std::ffi::{OsStr, OsString};
use std::path::PathBuf;

#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Env {
    /// `HOME`: where the theme folder goes by default, and one place to look for Omarchy.
    pub home: Option<PathBuf>,
    /// `OMARCHY_PATH`: Omarchy's install folder.
    pub omarchy_path: Option<PathBuf>,
    /// `XDG_CONFIG_HOME` and `XDG_STATE_HOME`, for the mood command (default `~/.config` and
    /// `~/.local/state`).
    pub config_home: Option<PathBuf>,
    pub state_home: Option<PathBuf>,
    /// `OMARCHY_PACKAGED_THEMES_PATH`: where Omarchy's packaged themes are (Omarchy's own default
    /// is `/usr/share/omarchy/themes`).
    pub packaged_themes: Option<PathBuf>,
    /// `EGGENTIC_MOOD_AGENT`: the agent that fills in a mood's values (default `claude -p`).
    pub mood_agent: Option<String>,
    /// `XDG_DATA_HOME`, for the installed skins (default `~/.local/share`), and `EGGENTIC_SKINS`,
    /// their folder itself.
    pub data_home: Option<PathBuf>,
    pub skins: Option<PathBuf>,
}

impl Env {
    /// The struct for these `(name, value)` pairs. Other names are ignored; when a name comes
    /// twice, the last one wins.
    pub fn from_vars<I, K, V>(vars: I) -> Env
    where
        I: IntoIterator<Item = (K, V)>,
        K: AsRef<OsStr>,
        V: Into<OsString>,
    {
        let mut env = Env::default();
        for (name, value) in vars {
            match name.as_ref().to_str() {
                Some("HOME") => env.home = Some(PathBuf::from(value.into())),
                Some("OMARCHY_PATH") => env.omarchy_path = Some(PathBuf::from(value.into())),
                Some("XDG_CONFIG_HOME") => env.config_home = Some(PathBuf::from(value.into())),
                Some("XDG_STATE_HOME") => env.state_home = Some(PathBuf::from(value.into())),
                Some("OMARCHY_PACKAGED_THEMES_PATH") => env.packaged_themes = Some(PathBuf::from(value.into())),
                Some("XDG_DATA_HOME") => env.data_home = Some(PathBuf::from(value.into())),
                Some("EGGENTIC_SKINS") => env.skins = Some(PathBuf::from(value.into())),
                Some("EGGENTIC_MOOD_AGENT") => env.mood_agent = value.into().into_string().ok(),
                _ => {}
            }
        }
        env
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reads_its_own_names_only() {
        let env = Env::from_vars([("HOME", "/h"), ("OMARCHY_PATH", "/o"), ("PATH", "/bin"), ("HOME", "/h2")]);
        assert_eq!(env, Env { home: Some("/h2".into()), omarchy_path: Some("/o".into()), ..Env::default() });
        let env = Env::from_vars([("XDG_CONFIG_HOME", "/c"), ("XDG_STATE_HOME", "/s"), ("EGGENTIC_MOOD_AGENT", "codex exec"), ("SHELL", "/bin/sh")]);
        assert_eq!(env, Env { config_home: Some("/c".into()), state_home: Some("/s".into()), mood_agent: Some("codex exec".into()), ..Env::default() });
        let env = Env::from_vars([("OMARCHY_PACKAGED_THEMES_PATH", "/p")]);
        assert_eq!(env, Env { packaged_themes: Some("/p".into()), ..Env::default() });
    }
}
