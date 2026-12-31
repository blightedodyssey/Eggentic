//! The colour reader against Omarchy's own: for every built-in theme of Omarchy quattro (the new
//! kind with names, some with only a `theme.toml`) and of Omarchy 3.8.4 (the old kind with
//! `color0` to `color15`), the palette `omarchy-theme-color --all` printed on quattro has to come
//! out the same, key for key. The fixtures and how they were made are in
//! `tests/fixtures/omarchy/` (`make.sh`, `SOURCE`).

use std::collections::{BTreeMap, HashMap};
use std::path::{Path, PathBuf};

use eggentic_theme::omarchy::{as_omarchy_shows, colors_toml, palette};
use eggentic_theme::omarchy_colors::{palette_from_resolved, palette_from_toml, parse, resolve};
use eggentic_theme::{presets, readable};

fn fixtures(kind: &str) -> Vec<PathBuf> {
    let root = Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures/omarchy").join(kind);
    let mut out: Vec<PathBuf> = std::fs::read_dir(&root).unwrap().flatten().map(|e| e.path()).filter(|p| p.is_dir()).collect();
    out.sort();
    out
}

fn expected(dir: &Path) -> HashMap<String, String> {
    std::fs::read_to_string(dir.join("resolved.tsv"))
        .unwrap()
        .lines()
        .filter_map(|l| l.split_once('\t'))
        .map(|(k, v)| (k.to_string(), v.to_string()))
        .collect()
}

/// Every theme of `kind`, read as Omarchy reads it: the whole resolved palette and the 22 colours.
fn check_kind(kind: &str) -> (usize, usize) {
    let (mut themes, mut keys) = (0, 0);
    for dir in fixtures(kind) {
        let name = dir.file_name().unwrap().to_string_lossy().to_string();
        let text = std::fs::read_to_string(dir.join("colors.toml")).unwrap();
        let ours: BTreeMap<String, String> = resolve(&parse(&text), dir.join("light.mode").exists()).into_iter().collect();
        let want: BTreeMap<String, String> = expected(&dir).into_iter().collect();
        assert_eq!(ours, want, "{kind}/{name}: the whole resolved palette");
        let p = palette_from_toml(&text, dir.join("light.mode").exists()).unwrap_or_else(|e| panic!("{kind}/{name}: {e}"));
        assert_eq!(p, palette_from_resolved(&expected(&dir)).unwrap(), "{kind}/{name}");
        for i in 0..16 {
            assert_eq!(p.colors[i].hex(), want[&format!("color{i}")].to_ascii_lowercase(), "{kind}/{name} color{i}");
        }
        themes += 1;
        keys += want.len();
    }
    (themes, keys)
}

#[test]
fn every_built_in_quattro_theme_reads_as_omarchy_reads_it() {
    let (themes, keys) = check_kind("quattro");
    println!("quattro: {themes} themes, {keys} resolved keys, all the same as Omarchy's");
    assert_eq!(themes, 31, "every built-in theme of quattro");
    let from_theme_toml = fixtures("quattro").iter().filter(|d| std::fs::read_to_string(d.join("from")).unwrap().trim() == "theme.toml").count();
    assert_eq!(from_theme_toml, 7, "the themes with only a theme.toml are among them");
}

#[test]
fn every_old_kind_theme_reads_as_omarchy_quattro_reads_it() {
    let (themes, keys) = check_kind("v3");
    println!("old kind (3.8.4): {themes} themes, {keys} resolved keys, all the same as Omarchy's");
    assert_eq!(themes, 19, "every built-in theme of 3.8.4");
}

#[test]
fn a_theme_with_names_only_has_all_sixteen_terminal_colours() {
    let text = "background = \"#101010\"\nforeground = \"#d0d0d0\"\naccent = \"#3388ff\"\nred = \"#cc3333\"\ngreen = \"#33cc33\"\nyellow = \"#cccc33\"\nblue = \"#3333cc\"\nmagenta = \"#cc33cc\"\ncyan = \"#33cccc\"\n";
    let p = palette_from_toml(text, false).unwrap();
    assert_eq!(p.colors[1].hex(), "#cc3333");
    assert_eq!(p.colors[9].hex(), "#d65c5c", "bright_red is red mixed 20% towards white, as Omarchy mixes it");
    assert_eq!(p.colors[0], p.background);
    assert_eq!(p.colors[7], p.foreground);
    assert_eq!(p.colors[8], p.foreground, "muted falls back to dark_foreground, then the foreground");
    assert_eq!(p.cursor, p.foreground, "the cursor is bright_foreground, which falls back to the foreground");
    let e = palette_from_toml("background = \"#101010\"\nforeground = \"#d0d0d0\"\naccent = \"#3388ff\"\n", false).unwrap_err();
    assert!(e.contains("color1 (it has neither red nor color1)"), "a hue Omarchy can't fill either is named: {e}");
}

#[test]
fn background_or_foreground_missing_is_said_plainly() {
    let e = palette_from_toml("accent = \"#ffffff\"\n", false).unwrap_err();
    assert!(e.contains("no background"), "{e}");
}

#[test]
fn what_the_wallpaper_command_writes_reads_back_on_quattro() {
    let mut dark = 0;
    for name in presets::names() {
        let raw = presets::preset(name).unwrap();
        if raw["dark"].as_bool() != Some(true) {
            continue;
        }
        let p = palette(&readable::readable(&raw).unwrap()).unwrap();
        assert_eq!(palette_from_toml(&colors_toml(&p), false).unwrap(), as_omarchy_shows(&p), "{name}");
        dark += 1;
    }
    assert_eq!(dark, 21);
}
