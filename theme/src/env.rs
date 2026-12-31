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
    fn reads_home_and_omarchy_path_only() {
        let env = Env::from_vars([("HOME", "/h"), ("OMARCHY_PATH", "/o"), ("PATH", "/bin"), ("HOME", "/h2")]);
        assert_eq!(env, Env { home: Some("/h2".into()), omarchy_path: Some("/o".into()) });
    }
}
