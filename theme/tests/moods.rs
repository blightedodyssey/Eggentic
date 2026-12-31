//! The mood command end to end, on a made-up home folder and a stand-in for Hyprland and Omarchy
//! that records every command. Run with `cargo test --test moods -- --nocapture` to see the test
//! mood's values and checks.

use std::cell::RefCell;
use std::path::PathBuf;
use std::rc::Rc;

use eggentic_theme::contrast::ratio;
use eggentic_theme::env::Env;
use eggentic_theme::mood::cli::{run, World};
use eggentic_theme::mood::colors::{checks, parse_colors_toml};
use eggentic_theme::mood::desktop::{Runner, FORBIDDEN, LOOK_FILE, MARKER, MOOD_THEME};
use eggentic_theme::omarchy::{colors_toml, palette};
use eggentic_theme::{presets, readable};

const TEST_WORDS: &str = "today feeling confident, feeling contrastable, medium colors, nothing super light, nothing super dark";
const TEST_VALUES: &str = include_str!("fixtures/moods/confident-contrastable.json");

/// Stands in for hyprctl, omarchy-theme-set and omarchy-shell.
struct Desk {
    log: Rc<RefCell<Vec<String>>>,
    current: PathBuf,
    config_errors: Option<String>,
}

impl Runner for Desk {
    fn run(&mut self, program: &str, args: &[&str]) -> Result<String, String> {
        self.log.borrow_mut().push(format!("{program} {}", args.join(" ")));
        match (program, args) {
            ("hyprctl", ["--batch", _]) => Ok(match &self.config_errors {
                Some(e) => format!("ok\n{e}\n"),
                None => "ok\n\n".into(),
            }),
            ("hyprctl", ["-j", "activeworkspace"]) => Ok(r#"{"id":3,"name":"3"}"#.into()),
            ("hyprctl", ["eval", _]) => Ok("ok".into()),
            ("omarchy-shell", _) => Ok(String::new()),
            // Omarchy's own reader of a theme.toml: the tests keep what it would print beside it.
            ("omarchy-theme-unpack", ["--colors", file]) => {
                let staged = std::path::Path::new(file).with_file_name("unpacked-colors.toml");
                std::fs::read_to_string(&staged).map_err(|e| format!("omarchy-theme-unpack: {e}"))
            }
            ("omarchy-theme-set", [name]) => {
                std::fs::write(&self.current, format!("{name}\n")).unwrap();
                Ok(String::new())
            }
            _ => Err(format!("the stand-in doesn't know {program} {args:?}")),
        }
    }
}

struct Home {
    root: PathBuf,
    env: Env,
    log: Rc<RefCell<Vec<String>>>,
}

impl Home {
    fn new(tag: &str) -> Home {
        let root = std::env::temp_dir().join(format!("eggentic-moods-{tag}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&root);
        let themes = root.join(".config/omarchy/themes");
        for (name, preset) in [("tokyo-night", "Tokyo Night"), ("nord", "Nord")] {
            let dir = themes.join(name);
            std::fs::create_dir_all(dir.join("backgrounds")).unwrap();
            let p = palette(&readable::readable(&presets::preset(preset).unwrap()).unwrap()).unwrap();
            std::fs::write(dir.join("colors.toml"), colors_toml(&p)).unwrap();
            std::fs::write(dir.join("backgrounds/1-hills.png"), b"not really a picture").unwrap();
        }
        let current = root.join(".local/state/omarchy/current");
        std::fs::create_dir_all(&current).unwrap();
        std::fs::write(current.join("theme.name"), "tokyo-night\n").unwrap();
        let env = Env { home: Some(root.clone()), ..Env::default() };
        Home { root, env, log: Rc::default() }
    }

    fn desk(&self, errors: Option<&str>) -> Desk {
        Desk { log: self.log.clone(), current: self.current_file(), config_errors: errors.map(str::to_string) }
    }

    fn current_file(&self) -> PathBuf {
        self.root.join(".local/state/omarchy/current/theme.name")
    }

    fn current(&self) -> String {
        std::fs::read_to_string(self.current_file()).unwrap().trim().to_string()
    }

    fn look(&self) -> PathBuf {
        self.root.join(".local/state/omarchy/toggles/hypr").join(LOOK_FILE)
    }

    fn mood_theme(&self) -> PathBuf {
        self.root.join(".config/omarchy/themes").join(MOOD_THEME)
    }

    fn mood(&self, args: &[&str], desk: &mut Desk, agent: &mut dyn FnMut(&str) -> Result<String, String>) -> Result<String, String> {
        let args: Vec<String> = args.iter().map(|s| s.to_string()).collect();
        let mut w = World { env: &self.env, runner: desk, ask: agent, stdin: &mut std::io::empty() };
        run(&args, &mut w)
    }
}

impl Drop for Home {
    fn drop(&mut self) {
        let _ = std::fs::remove_dir_all(&self.root);
    }
}

fn no_agent(_: &str) -> Result<String, String> {
    panic!("no agent may be asked here")
}

fn assert_harmless(log: &[String]) {
    for cmd in log {
        for word in FORBIDDEN {
            assert!(!cmd.contains(word), "{cmd:?} contains {word:?}");
        }
    }
}

#[test]
fn the_test_mood_reshapes_the_theme_and_every_colour_still_reads() {
    let h = Home::new("test-mood");
    let mut asked = String::new();
    let mut agent = |prompt: &str| {
        asked = prompt.to_string();
        Ok(format!("Sure! Here is the mood:\n```json\n{TEST_VALUES}```"))
    };
    let out = h.mood(&[TEST_WORDS], &mut h.desk(None), &mut agent).unwrap();
    println!("{out}");
    assert!(asked.contains(TEST_WORDS), "the agent got the words");

    assert_eq!(h.current(), MOOD_THEME);
    let dir = h.mood_theme();
    assert!(dir.join(MARKER).is_file());
    assert!(dir.join("backgrounds/1-hills.png").is_symlink(), "the wallpaper is linked, not copied");
    assert!(std::fs::read_to_string(dir.join("hyprland.conf")).unwrap().contains("rounding = 0"), "square corners");
    assert!(std::fs::read_to_string(dir.join("hyprland.lua")).unwrap().contains("rounding = 0,"), "square corners on quattro too");
    let p = parse_colors_toml(&std::fs::read_to_string(dir.join("colors.toml")).unwrap()).unwrap();
    let bad: Vec<_> = checks(&p).into_iter().filter(|c| !c.pass()).collect();
    assert!(bad.is_empty(), "{bad:?}");

    // "medium colors, nothing super light, nothing super dark"
    let bg = p.background.hsl().2;
    assert!((0.10..=0.20).contains(&bg), "medium background, not near black: {bg}");
    for (i, c) in p.colors.iter().enumerate().skip(1) {
        assert!(c.hsl().2 <= 0.845, "color{i} {} is not super light", c.hex());
    }
    assert!(p.foreground.hsl().2 <= 0.845, "foreground {} is not super light", p.foreground.hex());
    // "contrastable": more room between text and background than the theme had
    let base = parse_colors_toml(&std::fs::read_to_string(h.root.join(".config/omarchy/themes/tokyo-night/colors.toml")).unwrap()).unwrap();
    // "contrastable": every coloured text stands out more from the background than in the theme.
    // The body text may stand out a little less, because "nothing super light" caps it.
    for (a, b) in checks(&base).iter().zip(checks(&p).iter()) {
        println!("{:10} {:5.2}:1 -> {:5.2}:1", a.what, a.value, b.value);
        if a.what == "accent" || ["1", "2", "3", "4", "5", "6", "9", "10", "11", "12", "13", "14"].iter().any(|n| a.what == format!("color{n}")) {
            assert!(b.value > a.value, "{} stands out more: {:.2} -> {:.2}", a.what, a.value, b.value);
        }
    }
    assert!(ratio(p.foreground, p.background) > 7.0, "body text still reads easily");

    let look = std::fs::read_to_string(h.look()).unwrap();
    assert!(look.contains("gaps_in = 4, gaps_out = 8, border_size = 3"), "{look}");
    assert!(!look.contains("animations"), "calm keeps Omarchy's animations");
    let last = std::fs::read_to_string(h.root.join(".local/state/eggentic/moods/last.json")).unwrap();
    assert!(last.contains("\"creatures\": \"bold\"") && last.contains("\"base\": \"tokyo-night\""), "{last}");

    let log = h.log.borrow();
    assert_eq!(*log, ["hyprctl configerrors", "hyprctl --batch reload ; configerrors", "omarchy-theme-set eggentic-mood"]);
    assert_harmless(&log);
}

#[test]
fn an_answer_off_the_list_changes_nothing() {
    let h = Home::new("bad-answer");
    let answers = [
        "I'd go for something bold!".to_string(),
        TEST_VALUES.replace("\"background_lightness\": 0.13", "\"background_lightness\": 0.02"),
        TEST_VALUES.replace("\"tiles\": \"keep\"", "\"tiles\": \"keep\", \"run\": \"hyprctl dispatch exit\""),
    ];
    for a in answers {
        let mut agent = |_: &str| Ok(a.clone());
        assert!(h.mood(&[TEST_WORDS], &mut h.desk(None), &mut agent).is_err(), "{a}");
    }
    assert!(h.log.borrow().is_empty(), "no command ran");
    assert!(!h.mood_theme().exists() && !h.look().exists());
    assert_eq!(h.current(), "tokyo-night");
}

#[test]
fn a_dry_run_shows_the_values_and_changes_nothing() {
    let h = Home::new("dry");
    let mut agent = |_: &str| Ok(TEST_VALUES.to_string());
    let out = h.mood(&[TEST_WORDS, "--dry-run"], &mut h.desk(None), &mut agent).unwrap();
    assert!(out.contains("19 of 19 checks pass") && out.contains("nothing was changed"), "{out}");
    assert!(h.log.borrow().is_empty() && !h.mood_theme().exists());
}

#[test]
fn settings_hyprland_refuses_are_taken_back() {
    let h = Home::new("refused");
    std::fs::create_dir_all(h.look().parent().unwrap()).unwrap();
    std::fs::write(h.look(), "-- the mood from before\n").unwrap();
    let mut agent = |_: &str| Ok(TEST_VALUES.to_string());
    let e = h.mood(&[TEST_WORDS], &mut h.desk(Some("eggentic-mood.lua:3: unknown key")), &mut agent).unwrap_err();
    assert!(e.contains("taken back"), "{e}");
    assert_eq!(std::fs::read_to_string(h.look()).unwrap(), "-- the mood from before\n");
    assert_eq!(h.current(), "tokyo-night", "the theme wasn't set");
}

#[test]
fn the_last_mood_and_named_moods_need_no_agent() {
    let h = Home::new("named");
    let mut agent = |_: &str| Ok(TEST_VALUES.to_string());
    h.mood(&[TEST_WORDS], &mut h.desk(None), &mut agent).unwrap();
    let first = std::fs::read_to_string(h.mood_theme().join("colors.toml")).unwrap();

    // Another theme in between, then the key: the same colours come back.
    std::fs::write(h.current_file(), "nord\n").unwrap();
    h.mood(&["last"], &mut h.desk(None), &mut no_agent).unwrap();
    assert_eq!(h.current(), MOOD_THEME);
    assert_eq!(std::fs::read_to_string(h.mood_theme().join("colors.toml")).unwrap(), first);

    h.mood(&["save", "Confident Day"], &mut h.desk(None), &mut no_agent).unwrap();
    assert!(h.mood(&["save", "confident-day"], &mut h.desk(None), &mut no_agent).unwrap_err().contains("--force"));
    assert_eq!(h.mood(&["list"], &mut h.desk(None), &mut no_agent).unwrap(), "confident-day");

    // A named mood shapes the theme that is on now.
    std::fs::write(h.current_file(), "nord\n").unwrap();
    let out = h.mood(&["use", "confident-day"], &mut h.desk(None), &mut no_agent).unwrap();
    assert!(out.contains("colours from the theme nord"), "{out}");
    assert_ne!(std::fs::read_to_string(h.mood_theme().join("colors.toml")).unwrap(), first);

    let out = h.mood(&["off"], &mut h.desk(None), &mut no_agent).unwrap();
    assert!(out.contains("back to nord"), "{out}");
    assert_eq!(h.current(), "nord");
    assert!(!h.look().exists());
    assert_eq!(h.mood(&["forget", "confident-day"], &mut h.desk(None), &mut no_agent).unwrap(), "forgot the mood confident-day");
    assert!(h.mood(&["use", "confident-day"], &mut h.desk(None), &mut no_agent).is_err());
    assert_harmless(&h.log.borrow());
}

#[test]
fn tiles_change_only_the_workspace_with_the_keyboard() {
    let h = Home::new("tiles");
    let values = TEST_VALUES.replace("\"tiles\": \"keep\"", "\"tiles\": \"scrolling\"").replace("\"calm\"", "\"still\"");
    let file = h.root.join("values.json");
    std::fs::write(&file, values).unwrap();
    h.mood(&["--values", file.to_str().unwrap()], &mut h.desk(None), &mut no_agent).unwrap();
    let log = h.log.borrow();
    assert!(log.contains(&r#"hyprctl eval o.workspace_mode({ workspace = "3", mode = "scrolling" })"#.to_string()), "{log:?}");
    assert!(std::fs::read_to_string(h.look()).unwrap().contains("animations = { enabled = false }"), "still: no animations");
    assert_harmless(&log);
}

#[test]
fn a_folder_called_eggentic_mood_that_isnt_ours_is_left_alone() {
    let h = Home::new("not-ours");
    std::fs::create_dir_all(h.mood_theme()).unwrap();
    std::fs::write(h.mood_theme().join("colors.toml"), "mine").unwrap();
    let mut agent = |_: &str| Ok(TEST_VALUES.to_string());
    assert!(h.mood(&[TEST_WORDS], &mut h.desk(None), &mut agent).unwrap_err().contains("not Eggentic's"));
    assert_eq!(std::fs::read_to_string(h.mood_theme().join("colors.toml")).unwrap(), "mine");
    assert!(h.log.borrow().is_empty());
}



/// One built-in theme of Omarchy, as the fixtures in `tests/fixtures/omarchy/KIND/NAME` have it:
/// the folder Omarchy ships (a `colors.toml`, or a `theme.toml` that Omarchy's
/// `omarchy-theme-unpack` reads), and the `colors.toml` it stages for it when it is on.
fn packaged_theme(h: &Home, kind: &str, name: &str) -> (PathBuf, bool) {
    let fixture = std::path::Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures/omarchy").join(kind).join(name);
    let staged = std::fs::read_to_string(fixture.join("colors.toml")).unwrap();
    let from_toml = std::fs::read_to_string(fixture.join("from")).unwrap().trim() == "theme.toml";
    let dir = h.root.join("packaged").join(name);
    std::fs::create_dir_all(dir.join("backgrounds")).unwrap();
    if from_toml {
        std::fs::write(dir.join("theme.toml"), "[colors]\n# read by omarchy-theme-unpack\n").unwrap();
        std::fs::write(dir.join("unpacked-colors.toml"), &staged).unwrap();
    } else {
        std::fs::write(dir.join("colors.toml"), &staged).unwrap();
    }
    if fixture.join("light.mode").exists() {
        std::fs::write(dir.join("light.mode"), "").unwrap();
    }
    std::fs::write(dir.join("backgrounds/1.png"), b"a picture").unwrap();
    (fixture, from_toml)
}

fn mood_on_every_built_in_theme(kind: &str) -> (usize, usize) {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures/omarchy").join(kind);
    let mut names: Vec<String> = std::fs::read_dir(&root).unwrap().flatten().map(|e| e.file_name().to_string_lossy().into_owned()).collect();
    names.sort();
    let (mut themes, mut from_toml_count) = (0, 0);
    for name in &names {
        let mut h = Home::new(&format!("{kind}-{name}"));
        std::fs::remove_dir_all(h.root.join(".config/omarchy/themes")).unwrap();
        h.env.packaged_themes = Some(h.root.join("packaged"));
        let (fixture, from_toml) = packaged_theme(&h, kind, name);
        from_toml_count += from_toml as usize;
        let file = h.root.join("values.json");
        std::fs::write(&file, TEST_VALUES).unwrap();

        // 1. The theme is on: its colours come from what Omarchy staged for it.
        let current = h.root.join(".local/state/omarchy/current/theme");
        std::fs::create_dir_all(&current).unwrap();
        std::fs::copy(fixture.join("colors.toml"), current.join("colors.toml")).unwrap();
        if fixture.join("light.mode").exists() {
            std::fs::write(current.join("light.mode"), "").unwrap();
        }
        std::fs::write(h.current_file(), format!("{name}\n")).unwrap();
        let out = h.mood(&["--values", file.to_str().unwrap()], &mut h.desk(None), &mut no_agent).unwrap_or_else(|e| panic!("{kind}/{name}: {e}"));
        assert!(out.contains(&format!("colours from the theme {name} ({}", current.join("colors.toml").display())), "{kind}/{name}: {out}");
        let written = std::fs::read_to_string(h.mood_theme().join("colors.toml")).unwrap();
        let p = parse_colors_toml(&written).unwrap();
        let bad: Vec<_> = checks(&p).into_iter().filter(|c| !c.pass()).collect();
        assert!(bad.is_empty(), "{kind}/{name}: {bad:?}");
        assert!(written.contains("bright_red = ") && written.contains("color9 = "), "{kind}/{name}: both kinds written");
        assert!(h.mood_theme().join("hyprland.lua").is_file() && h.mood_theme().join("backgrounds/1.png").is_symlink(), "{kind}/{name}");

        // 2. Another theme is on, and the mood is made from this one: its own folder is read
        //    (a theme.toml through omarchy-theme-unpack).
        std::fs::write(h.current_file(), "eggentic-mood\n").unwrap();
        std::fs::remove_file(current.join("colors.toml")).unwrap();
        let out = h.mood(&["last"], &mut h.desk(None), &mut no_agent).unwrap_or_else(|e| panic!("{kind}/{name} last: {e}"));
        let want = if from_toml { "theme.toml (through omarchy-theme-unpack)" } else { "colors.toml" };
        assert!(out.contains(&format!("{}/{want}", h.root.join("packaged").join(name).display())), "{kind}/{name}: {out}");
        assert_eq!(std::fs::read_to_string(h.mood_theme().join("colors.toml")).unwrap(), written, "{kind}/{name}: the same colours either way");
        assert_harmless(&h.log.borrow());
        themes += 1;
    }
    (themes, from_toml_count)
}

#[test]
fn the_test_mood_works_on_every_built_in_theme_of_omarchy_quattro() {
    let (themes, from_toml) = mood_on_every_built_in_theme("quattro");
    println!("quattro: the test mood went on all {themes} built-in themes ({from_toml} with only a theme.toml), every check passing");
    assert_eq!((themes, from_toml), (31, 7));
}

#[test]
fn the_test_mood_works_on_every_old_kind_theme() {
    let (themes, _) = mood_on_every_built_in_theme("v3");
    println!("old kind (3.8.4): the test mood went on all {themes} built-in themes, every check passing");
    assert_eq!(themes, 19);
}

#[test]
fn a_theme_toml_without_omarchy_to_read_it_is_said_plainly() {
    let mut h = Home::new("no-unpack");
    h.env.packaged_themes = Some(h.root.join("packaged"));
    let dir = h.root.join("packaged/bound");
    std::fs::create_dir_all(&dir).unwrap();
    std::fs::write(dir.join("theme.toml"), "[colors]\n").unwrap();
    std::fs::write(h.current_file(), "nord\n").unwrap();
    let mut agent = |_: &str| Ok(TEST_VALUES.to_string());
    let e = h.mood(&[TEST_WORDS, "--base", "bound"], &mut h.desk(None), &mut agent).unwrap_err();
    assert!(e.contains("has only a theme.toml") && e.contains("omarchy-theme-unpack"), "{e}");
    assert!(!h.mood_theme().exists());
}
