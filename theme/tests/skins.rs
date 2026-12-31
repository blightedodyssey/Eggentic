//! Skins end to end: Eggentic's own packs, on a made-up home folder with a stand-in for Hyprland
//! and Omarchy that records every command and can fail at any of them.

use std::cell::{Cell, RefCell};
use std::collections::BTreeMap;
use std::path::{Path, PathBuf};
use std::rc::Rc;

use eggentic_theme::contrast::ratio;
use eggentic_theme::env::Env;
use eggentic_theme::mood;
use eggentic_theme::mood::desktop::{Runner, FORBIDDEN, LOOK_FILE, MOOD_THEME};
use eggentic_theme::omarchy::{colors_toml, palette, Palette};
use eggentic_theme::omarchy_colors::palette_from_toml;
use eggentic_theme::skin::cli::run;
use eggentic_theme::skin::desktop::{MARKER, SKIN_FILE, SKIN_THEME};
use eggentic_theme::skin::look::{faint, look};
use eggentic_theme::skin::pack::load;
use eggentic_theme::{presets, readable};

const PACKS: [&str; 4] = ["cozy", "showdown", "detective", "grill"];

fn art(name: &str) -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../art").join(name)
}

fn preset(name: &str) -> Palette {
    palette(&readable::readable(&presets::preset(name).unwrap()).unwrap()).unwrap()
}

fn copy(from: &Path, to: &Path) {
    std::fs::create_dir_all(to).unwrap();
    for e in std::fs::read_dir(from).unwrap().flatten() {
        let target = to.join(e.file_name());
        if e.path().is_dir() { copy(&e.path(), &target) } else { std::fs::write(target, std::fs::read(e.path()).unwrap()).unwrap() }
    }
}

/// Every file under `root` with a sum of what is in it, but for the lock, which stays.
fn files(root: &Path) -> BTreeMap<PathBuf, u64> {
    let sum = |b: Vec<u8>| b.iter().fold(b.len() as u64, |h, b| h.wrapping_mul(1_099_511_628_211) ^ u64::from(*b));
    let mut out = BTreeMap::new();
    let mut todo = vec![root.to_path_buf()];
    while let Some(d) = todo.pop() {
        for e in std::fs::read_dir(d).unwrap().flatten() {
            let p = e.path();
            if p.is_symlink() {
                out.insert(p.clone(), sum(std::fs::read_link(&p).unwrap().into_os_string().into_encoded_bytes()));
            } else if p.is_dir() {
                todo.push(p);
            } else if !p.ends_with("eggentic/skin/lock") {
                out.insert(p.clone(), sum(std::fs::read(&p).unwrap()));
            }
        }
    }
    out
}

struct Home {
    root: PathBuf,
    env: Env,
    log: Rc<RefCell<Vec<String>>>,
    /// The number of the command that fails, counted from 0; and all after it too when `down`.
    fail_at: Cell<Option<usize>>,
    down: Cell<bool>,
    errors: RefCell<String>,
    says: RefCell<String>,
}

struct Desk<'a>(&'a Home);

impl Runner for Desk<'_> {
    fn run(&mut self, program: &str, args: &[&str]) -> Result<String, String> {
        let h = self.0;
        let n = h.log.borrow().len();
        h.log.borrow_mut().push(format!("{program} {}", args.join(" ")));
        if h.fail_at.get().is_some_and(|f| n == f || (h.down.get() && n > f)) {
            return Err(format!("{program} fell over"));
        }
        match (program, args) {
            ("hyprctl", ["-j", "monitors"]) => Ok(r#"[{"width":1920,"height":1080}]"#.into()),
            ("hyprctl", ["-j", "activeworkspace"]) => Ok(r#"{"id":3}"#.into()),
            ("hyprctl", ["configerrors"]) => Ok(String::new()),
            ("hyprctl", ["--batch", _]) => Ok(format!("ok\n{}\n", if h.file(SKIN_FILE).exists() { h.errors.borrow().clone() } else { String::new() })),
            ("hyprctl", ["eval", _]) | ("omarchy-shell", _) | ("pacman", _) => Ok(String::new()),
            ("sh", ["-c", line, "sh", dir]) => {
                assert!(line.contains("omarchy-theme-unpack --check"));
                assert!(Path::new(dir).join("theme.toml").is_file());
                Ok(h.says.borrow().clone())
            }
            ("omarchy-theme-set", [name]) => {
                let dir = [h.themes(), h.builtin()].into_iter().map(|d| d.join(name)).find(|d| d.is_dir()).ok_or(format!("no theme {name}"))?;
                assert!(["theme.toml", "colors.toml", "alacritty.toml"].iter().any(|f| dir.join(f).is_file()), "{name} is a whole theme");
                std::fs::write(h.current_file(), format!("{name}\n")).unwrap();
                Ok(String::new())
            }
            _ => Err(format!("the stand-in doesn't know {program} {args:?}")),
        }
    }
}

impl Home {
    fn new(tag: &str) -> Home {
        let root = std::env::temp_dir().join(format!("eggentic-skins-{tag}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&root);
        let builtin = root.join("usr/themes");
        let env = Env { home: Some(root.clone()), packaged_themes: Some(builtin.clone()), ..Env::default() };
        let h = Home { root, env, log: Rc::default(), fail_at: Cell::default(), down: Cell::default(), errors: RefCell::default(), says: RefCell::default() };
        for (dir, name, colors) in [(h.themes(), "mine", "Nord"), (builtin, "tokyo-night", "Tokyo Night")] {
            std::fs::create_dir_all(dir.join(name)).unwrap();
            std::fs::write(dir.join(name).join("colors.toml"), colors_toml(&preset(colors))).unwrap();
        }
        std::fs::create_dir_all(h.current_file().parent().unwrap()).unwrap();
        std::fs::write(h.current_file(), "mine\n").unwrap();
        std::fs::create_dir_all(h.file("")).unwrap();
        std::fs::write(h.file("persons-own.lua"), "-- mine").unwrap();
        for p in PACKS {
            h.ok(&["install", art(p).to_str().unwrap()]);
        }
        h.log.borrow_mut().clear();
        h
    }

    fn themes(&self) -> PathBuf {
        self.root.join(".config/omarchy/themes")
    }

    fn builtin(&self) -> PathBuf {
        self.root.join("usr/themes")
    }

    fn current_file(&self) -> PathBuf {
        self.root.join(".local/state/omarchy/current/theme.name")
    }

    fn current(&self) -> String {
        std::fs::read_to_string(self.current_file()).unwrap().trim().into()
    }

    /// A file in the folder that Hyprland loads.
    fn file(&self, name: &str) -> PathBuf {
        self.root.join(".local/state/omarchy/toggles/hypr").join(name)
    }

    fn state(&self) -> PathBuf {
        self.root.join(".local/state/eggentic/skin")
    }

    fn skin(&self, args: &[&str]) -> Result<String, String> {
        run(&args.iter().map(|s| s.to_string()).collect::<Vec<_>>(), &self.env, &mut Desk(self))
    }

    fn ok(&self, args: &[&str]) -> String {
        self.skin(args).unwrap_or_else(|e| panic!("{args:?}: {e}"))
    }

    fn mood(&self, args: &[&str]) -> String {
        let args: Vec<String> = args.iter().map(|s| s.to_string()).collect();
        let mut w = mood::cli::World { env: &self.env, runner: &mut Desk(self), ask: &mut |_| panic!("no agent may be asked"), stdin: &mut std::io::empty() };
        mood::cli::run(&args, &mut w).unwrap()
    }

    /// The skin that is really there: what the panel is told, and the room in the theme.
    fn shown(&self) -> Option<String> {
        if self.current() != SKIN_THEME {
            assert!(!self.themes().join(SKIN_THEME).exists() && !self.state().join("now.json").exists() && !self.file(SKIN_FILE).exists(), "half a skin is left");
            return None;
        }
        assert!(self.file(SKIN_FILE).is_file());
        let now: serde_json::Value = serde_json::from_slice(&std::fs::read(self.state().join("now.json")).unwrap()).unwrap();
        let skin = now["skin"].as_str().unwrap().to_string();
        assert!(Path::new(now["card"]["file"].as_str().unwrap()).is_file());
        let rooms = std::fs::read_dir(self.themes().join(SKIN_THEME).join("backgrounds")).unwrap().flatten();
        assert!(rooms.into_iter().all(|r| r.file_name().to_string_lossy().starts_with(&skin)), "the room is {skin}'s");
        Some(skin)
    }

    fn sets(&self) -> usize {
        self.log.borrow().iter().filter(|l| l.starts_with("omarchy-theme-set")).count()
    }
}

impl Drop for Home {
    fn drop(&mut self) {
        for cmd in self.log.borrow().iter() {
            for word in FORBIDDEN {
                assert!(std::thread::panicking() || !cmd.contains(word), "{cmd:?} contains {word:?}");
            }
        }
        let _ = std::fs::remove_dir_all(&self.root);
    }
}

#[test]
fn every_pack_reads_well_in_its_own_colours_and_in_every_dark_theme() {
    for name in PACKS {
        let pack = load(&art(name)).unwrap();
        assert_eq!(pack.name, name);
        assert!(pack.creatures.len() >= 12);
        let own = look(&pack, None, None).unwrap();
        assert_eq!(own.slots, pack.slots.iter().map(|(_, c)| *c).collect::<Vec<_>>(), "nothing is recoloured");
        for theme in presets::names() {
            let raw = presets::preset(theme).unwrap();
            if raw["dark"].as_bool() != Some(true) {
                continue;
            }
            let t = palette(&readable::readable(&raw).unwrap()).unwrap();
            let l = look(&pack, Some(&t), None).unwrap_or_else(|e| panic!("{name} in {theme}: {e}"));
            assert!(faint(&l).is_empty());
            assert_eq!(l.needs, pack.slot("needs"), "needs you keeps its colour");
            assert!(ratio(l.terminal.foreground, l.terminal.background) >= 4.5);
        }
        for (saturation, contrast) in [(-1.0, -1.0), (1.0, 1.0), (0.0, 0.0)] {
            for background_lightness in [0.04, 0.3] {
                let m = mood::values::Colors { saturation, contrast, background_lightness, text_lightness_max: 0.7 };
                look(&pack, None, Some(&m)).unwrap_or_else(|e| panic!("{name} in a mood: {e}"));
            }
        }
    }
}

#[test]
fn a_pack_knows_nothing_of_any_system() {
    for name in PACKS {
        for file in ["skin.json", "manifest.json"] {
            let text = std::fs::read_to_string(art(name).join(file)).unwrap().to_lowercase();
            for word in ["omarchy", "hypr", "qml", "quickshell", "linux", "windows.", ".config", "/usr", "~/", "bash"] {
                assert!(!text.contains(word), "{name}/{file} says {word}");
            }
        }
    }
}

#[test]
fn a_bad_pack_is_refused_with_one_sentence() {
    type Break = fn(&Path);
    fn edit(f: PathBuf, from: &str, to: &str) {
        let t = std::fs::read_to_string(&f).unwrap();
        assert!(t.contains(from), "{from}");
        std::fs::write(f, t.replacen(from, to, 1)).unwrap();
    }
    fn paint(f: PathBuf, p: [u8; 4]) {
        let mut i = image::open(&f).unwrap().to_rgba8();
        i.put_pixel(3, 4, image::Rgba(p));
        i.save(f).unwrap();
    }
    let cases: [(&str, Break); 20] = [
        ("manifest.json is missing", |d| std::fs::remove_file(d.join("manifest.json")).unwrap()),
        ("not good JSON", |d| std::fs::write(d.join("skin.json"), "{").unwrap()),
        ("I read eggentic-skin/1", |d| edit(d.join("skin.json"), "eggentic-skin/1", "eggentic-skin/9")),
        ("which is not in the palette", |d| edit(d.join("skin.json"), "\"panel_edge\"", "\"gold\"")),
        ("is not a colour like", |d| edit(d.join("skin.json"), "#2b1e1a", "#2b1e1")),
        ("not a plain file name", |d| edit(d.join("skin.json"), "fonts/Dep", "../Dep")),
        ("not a plain file name", |d| edit(d.join("skin.json"), "fonts/Dep", "/etc/Dep")),
        ("has to be plain words", |d| edit(d.join("skin.json"), "All tidy.", "<b>All tidy")),
        ("not a creature of the pack", |d| edit(d.join("skin.json"), "\"bytebat\": {", "\"byteboy\": {")),
        ("sleep_rows has to be", |d| edit(d.join("skin.json"), "\"sleep_rows\": 12", "\"sleep_rows\": 24")),
        ("which is no state", |d| edit(d.join("skin.json"), "\"creature_lines\": {\n    \"kernel-kit\": {", "\"creature_lines\": {\n    \"kernel-kit\": {\n      \"angry\": [\"Grr.\"],")),
        ("needs its family's name", |d| edit(d.join("skin.json"), "Departure Mono", "Mono' }")),
        ("lacks the colour needs", |d| edit(d.join("manifest.json"), "\"slot\": \"needs\"", "\"slot\": \"alarm\"")),
        ("no good name", |d| edit(d.join("manifest.json"), "\"skin\": \"cozy\"", "\"skin\": \"../cozy\"")),
        ("can't be called off", |d| edit(d.join("manifest.json"), "\"skin\": \"cozy\"", "\"skin\": \"off\"")),
        ("creatures/bytebat-done.png is missing", |d| std::fs::remove_file(d.join("creatures/bytebat-done.png")).unwrap()),
        ("which is not in the palette", |d| paint(d.join("creatures/gloop-done.png"), [1, 2, 3, 255])),
        ("half see-through at 3, 4", |d| paint(d.join("frame.png"), [51, 36, 31, 128])),
        ("has to be 640 by 360", |d| std::fs::write(d.join("wallpaper.png"), std::fs::read(d.join("frame.png")).unwrap()).unwrap()),
        ("over 1 MB", |d| std::fs::write(d.join("fonts/OFL.txt"), vec![b' '; (1 << 20) + 1]).unwrap()),
    ];
    let root = std::env::temp_dir().join(format!("eggentic-bad-packs-{}", std::process::id()));
    for (i, (want, spoil)) in cases.into_iter().enumerate() {
        let d = root.join(i.to_string());
        copy(&art("cozy"), &d);
        spoil(&d);
        let e = load(&d).unwrap_err();
        assert!(e.contains(want) && !e.contains('\n'), "{i}: {e}");
    }
    #[cfg(unix)]
    for (i, link) in ["creatures/gloop-done.png", "fonts"].into_iter().enumerate() {
        let d = root.join(format!("link-{i}"));
        copy(&art("cozy"), &d);
        let (at, aside) = (d.join(link), d.join("aside"));
        std::fs::rename(&at, &aside).unwrap();
        std::os::unix::fs::symlink(&aside, &at).unwrap();
        assert!(load(&d).unwrap_err().contains("is a link"));
    }
    std::fs::remove_dir_all(root).unwrap();
}

#[test]
fn a_bad_pack_doesnt_replace_a_good_one() {
    let h = Home::new("install");
    let bad = h.root.join("bad");
    copy(&art("cozy"), &bad);
    std::fs::remove_file(bad.join("frame.png")).unwrap();
    assert!(h.skin(&["install", bad.to_str().unwrap()]).unwrap_err().contains("frame.png is missing"));
    assert_eq!(h.ok(&["list"]).lines().count(), 4);
    let shelf = h.root.join(".local/share/eggentic/skins");
    assert!(!shelf.join("cozy/tools").exists() && !shelf.join("cozy/contact-sheet.png").exists(), "only what the skin needs");
}

#[test]
fn on_and_off_leaves_every_file_as_before() {
    let h = Home::new("on-off");
    let before = files(&h.root);
    h.ok(&["cozy"]);
    assert_eq!(h.shown().as_deref(), Some("cozy"));
    assert!(h.ok(&["list"]).contains("* cozy"));
    assert!(h.themes().join(SKIN_THEME).join(MARKER).is_file());
    h.ok(&["detective"]);
    assert_eq!(h.shown().as_deref(), Some("detective"));
    h.ok(&["cozy", "--colors", "theme"]);
    assert_eq!(h.sets(), 3);
    let toml = std::fs::read_to_string(h.themes().join(SKIN_THEME).join("theme.toml")).unwrap();
    let bg = preset("Nord").background.hex();
    assert!(toml.contains(&format!("background = \"{bg}\"")), "the terminal is the theme's");
    h.ok(&["off"]);
    assert_eq!(files(&h.root), before);
    assert!(h.ok(&["off"]).contains("nothing was changed"));
}

#[test]
fn the_terminal_colours_come_back_out_of_the_theme() {
    let h = Home::new("colours");
    h.ok(&["cozy"]);
    let toml = std::fs::read_to_string(h.themes().join(SKIN_THEME).join("theme.toml")).unwrap();
    let p = palette_from_toml(toml.split("[colors]").nth(1).unwrap(), false).unwrap();
    let l = look(&load(&art("cozy")).unwrap(), None, None).unwrap();
    assert_eq!(p, l.terminal);
    assert_eq!(p.colors[3], l.needs, "Omarchy's warning colour is needs you");
    assert!(!toml.contains("\nleft") && !toml.contains("\nright") && !toml.contains("\ncenter"), "a list of widgets would take Border-line's button away");
}

/// Whichever command fails, alone or with everything after it, the desktop ends as it was, or the
/// next `off` gets it there.
#[test]
fn every_step_that_fails_is_taken_back() {
    for start in [&[][..], &["showdown"][..]] {
        for down in [false, true] {
            for step in 0..12 {
                let h = Home::new("fail");
                let plain = files(&h.root);
                if !start.is_empty() {
                    h.ok(start);
                }
                let before = files(&h.root);
                let shown = h.shown();
                h.fail_at.set(Some(h.log.borrow().len() + step));
                h.down.set(down);
                let r = h.skin(&["cozy"]);
                h.fail_at.set(None);
                match r {
                    Ok(_) => assert_eq!(h.shown().as_deref(), Some("cozy"), "{start:?} {step}"),
                    Err(e) if e.contains("tries again") => {}
                    Err(e) => {
                        assert_eq!(h.shown(), shown, "{e}");
                        assert_eq!(files(&h.root), before, "{start:?} {step} {e}");
                    }
                }
                h.ok(&["off"]);
                assert_eq!(files(&h.root), plain, "off after {start:?} {step} {down}");
            }
        }
    }
}

#[test]
fn what_omarchy_or_hyprland_refuses_changes_nothing() {
    let h = Home::new("refused");
    let before = files(&h.root);
    *h.says.borrow_mut() = "theme.toml: windows.frame is not a setting\n".into();
    let e = h.skin(&["cozy"]).unwrap_err();
    assert!(e.contains("windows.frame") && e.contains("normal update"), "{e}");
    assert_eq!((files(&h.root), h.sets()), (before.clone(), 0));
    h.says.borrow_mut().clear();
    *h.errors.borrow_mut() = "line 4: no such thing".into();
    assert!(h.skin(&["cozy"]).unwrap_err().contains("everything was put back"));
    assert_eq!(files(&h.root), before);
}

#[test]
fn a_theme_the_person_picks_stays() {
    let h = Home::new("left");
    let before = files(&h.root);
    // With the hook, and without it.
    for hook in [true, false] {
        h.ok(&["cozy"]);
        std::fs::write(h.current_file(), "tokyo-night\n").unwrap();
        if hook { h.ok(&["left", "tokyo-night"]) } else { h.ok(&["off"]) };
        assert_eq!(h.current(), "tokyo-night");
        assert_eq!(h.shown(), None);
        std::fs::write(h.current_file(), "mine\n").unwrap();
        assert_eq!(files(&h.root), before);
    }
    assert_eq!(h.sets(), 2, "nothing set a theme over the person's");
    h.ok(&["cozy"]);
    h.ok(&["left", SKIN_THEME]);
    assert_eq!(h.shown().as_deref(), Some("cozy"), "the hook is called for the skin itself too");
}

#[test]
fn a_hook_that_comes_late_leaves_the_skin_alone() {
    let h = Home::new("late");
    let before = files(&h.root);
    h.ok(&["cozy"]);
    h.ok(&["left", "tokyo-night"]); // from a theme picked just before the skin
    assert_eq!(h.shown().as_deref(), Some("cozy"));
    h.ok(&["off"]);
    assert_eq!(files(&h.root), before);
}

#[test]
fn an_old_theme_with_only_a_terminals_colours_comes_back() {
    let h = Home::new("old-theme");
    let dir = h.themes().join("old");
    std::fs::create_dir_all(&dir).unwrap();
    std::fs::write(dir.join("alacritty.toml"), "x").unwrap();
    std::fs::write(h.current_file(), "old\n").unwrap();
    let before = files(&h.root);
    h.ok(&["cozy"]);
    h.ok(&["off"]);
    assert_eq!((h.current().as_str(), files(&h.root)), ("old", before));
}

#[test]
fn a_mood_that_fails_over_a_skin_leaves_nothing_behind() {
    let values = concat!(env!("CARGO_MANIFEST_DIR"), "/tests/fixtures/moods/confident-contrastable.json").to_string();
    for step in 0..14 {
        let h = Home::new("mood-fails");
        h.ok(&["cozy"]);
        let before = files(&h.root);
        h.fail_at.set(Some(h.log.borrow().len() + step));
        let mut w = mood::cli::World { env: &h.env, runner: &mut Desk(&h), ask: &mut |_| panic!("no agent may be asked"), stdin: &mut std::io::empty() };
        let r = mood::cli::run(&["--values".to_string(), values.clone()], &mut w);
        h.fail_at.set(None);
        match r {
            Err(e) => assert_eq!(files(&h.root), before, "{step}: {e}"),
            Ok(_) => assert!(std::fs::read_to_string(h.file(LOOK_FILE)).unwrap().contains("border_size = 0")),
        }
        h.mood(&["off"]);
        assert_eq!(h.shown().as_deref(), Some("cozy"));
        assert!(!h.file(LOOK_FILE).exists());
    }
}

#[test]
fn a_folder_of_that_name_that_isnt_ours_is_left_alone() {
    let h = Home::new("not-ours");
    let mine = h.themes().join(SKIN_THEME);
    std::fs::create_dir_all(&mine).unwrap();
    std::fs::write(mine.join("colors.toml"), "x").unwrap();
    let before = files(&h.root);
    assert!(h.skin(&["cozy"]).unwrap_err().contains("is not Eggentic's"));
    assert_eq!(files(&h.root), before);
}

#[test]
fn off_works_without_the_theme_from_before_and_without_the_state() {
    let h = Home::new("lost");
    h.ok(&["cozy"]);
    std::fs::remove_dir_all(h.themes().join("mine")).unwrap();
    assert!(h.ok(&["off"]).contains("not there any more"));
    assert_eq!((h.current().as_str(), h.shown()), ("tokyo-night", None));
    for spoil in ["", "{", "{\"format\": 9}"] {
        h.ok(&["cozy"]);
        if spoil.is_empty() { std::fs::remove_file(h.state().join("state.json")).unwrap() } else { std::fs::write(h.state().join("state.json"), spoil).unwrap() }
        h.ok(&["off"]);
        assert_eq!((h.current().as_str(), h.shown()), ("tokyo-night", None), "{spoil:?}");
    }
}

#[test]
fn a_mode_dresses_the_desktop_and_the_skin_comes_back() {
    let h = Home::new("modes");
    let plain = files(&h.root);
    h.ok(&["cozy"]);
    let sets = h.sets();
    h.ok(&["mode", "showdown"]);
    assert_eq!(h.shown().as_deref(), Some("showdown"));
    h.ok(&["mode", "detective"]);
    assert_eq!(h.sets(), sets + 2, "from one mode to the next in one change, never through off");
    h.ok(&["mode", "detective"]);
    assert_eq!(h.sets(), sets + 2, "the same again changes nothing");
    h.ok(&["mode", "off"]);
    assert_eq!(h.shown().as_deref(), Some("cozy"));
    // Without a skin, a mode goes back to the plain desktop.
    h.ok(&["off"]);
    h.ok(&["mode", "grill"]);
    assert_eq!(h.shown().as_deref(), Some("grill"));
    h.ok(&["mode", "off"]);
    assert_eq!(files(&h.root), plain);
    assert!(h.ok(&["mode", "off"]).contains("nothing was changed"));
}

#[test]
fn a_skin_chosen_in_a_mode_waits_and_off_is_the_way_out() {
    let h = Home::new("mode-skin");
    let plain = files(&h.root);
    h.ok(&["mode", "showdown"]);
    assert!(h.ok(&["cozy"]).contains("when the mode ends"));
    assert_eq!(h.shown().as_deref(), Some("showdown"));
    h.ok(&["mode", "off"]);
    assert_eq!(h.shown().as_deref(), Some("cozy"));
    h.ok(&["mode", "showdown"]);
    h.ok(&["off"]);
    assert_eq!(files(&h.root), plain, "plain Omarchy at once, not the skin below");
    h.ok(&["mode", "off"]);
    assert_eq!(files(&h.root), plain);
}

#[test]
fn a_mode_without_a_look_never_fails() {
    let h = Home::new("no-look");
    let plain = files(&h.root);
    assert!(h.ok(&["mode", "night-shift"]).contains("no look of its own"));
    assert_eq!(files(&h.root), plain);
    h.ok(&["cozy"]);
    h.ok(&["mode", "night-shift"]);
    assert_eq!(h.shown().as_deref(), Some("cozy"));
    h.ok(&["mode", "grill"]);
    h.ok(&["mode", "night-shift"]);
    assert_eq!(h.shown().as_deref(), Some("cozy"), "the mode's look goes, the skin is there");
    h.ok(&["mode", "off"]);
    h.ok(&["off"]);
    assert_eq!(files(&h.root), plain);
    for bad in ["../x", "Off", "", "a b"] {
        assert!(h.skin(&["mode", bad]).is_err(), "{bad:?}");
    }
}

/// The command dies at any moment: the stand-in panics, which is as sudden as a power cut.
#[test]
fn a_change_that_was_cut_off_is_finished_later() {
    for (first, second, want) in [(&["cozy"][..], &["mode", "grill"][..], Some("grill")), (&["cozy"], &["off"], None), (&["mode", "grill"], &["mode", "off"], None)] {
        for step in 0..8 {
            let h = Home::new("cut");
            let plain = files(&h.root);
            h.ok(first);
            let was = h.shown();
            struct Cut<'a>(Desk<'a>, usize);
            impl Runner for Cut<'_> {
                fn run(&mut self, p: &str, a: &[&str]) -> Result<String, String> {
                    if self.1 == 0 {
                        std::panic::resume_unwind(Box::new("cut"));
                    }
                    self.1 -= 1;
                    self.0.run(p, a)
                }
            }
            let args: Vec<String> = second.iter().map(|s| s.to_string()).collect();
            let r = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| run(&args, &h.env, &mut Cut(Desk(&h), step))));
            h.ok(&["sync"]);
            let now = h.shown();
            // Cut off before anything changed, the old look stands. After that the new one comes.
            assert!(now.as_deref() == want || (r.is_err() && now == was), "{second:?} {step}: {now:?}");
            h.ok(&["off"]);
            assert_eq!(files(&h.root), plain, "{second:?} {step}");
        }
    }
}

#[test]
fn two_changes_at_once_end_in_one_whole_look() {
    let h = Home::new("both");
    h.ok(&["cozy"]);
    let (root, env) = (h.root.clone(), h.env.clone());
    let one = move |mode: &'static str| {
        let (root, env) = (root.clone(), env.clone());
        std::thread::spawn(move || {
            let h = Home { root, env, log: Rc::default(), fail_at: Cell::default(), down: Cell::default(), errors: RefCell::default(), says: RefCell::default() };
            let r = h.skin(&["mode", mode]);
            std::mem::forget(h); // its folder belongs to the test
            r
        })
    };
    let all: Vec<_> = ["showdown", "grill", "detective"].into_iter().map(one).collect();
    for t in all {
        t.join().unwrap().unwrap();
    }
    assert!(["showdown", "grill", "detective"].contains(&h.shown().unwrap().as_str()));
    h.ok(&["mode", "off"]);
    assert_eq!(h.shown().as_deref(), Some("cozy"));
}

#[test]
fn a_mood_goes_over_the_skin_and_off_again() {
    let h = Home::new("mood");
    let values = concat!(env!("CARGO_MANIFEST_DIR"), "/tests/fixtures/moods/confident-contrastable.json");
    h.ok(&["cozy"]);
    let toml = || std::fs::read_to_string(h.themes().join(SKIN_THEME).join("theme.toml")).unwrap();
    let own = toml();
    h.mood(&["--values", values]);
    assert_eq!(h.shown().as_deref(), Some("cozy"), "the skin stays");
    assert!(toml() != own && h.file(LOOK_FILE).is_file());
    h.mood(&["last"]);
    h.mood(&["off"]);
    assert_eq!((toml(), h.file(LOOK_FILE).exists()), (own, false));
    h.mood(&["last"]);
    h.ok(&["off"]);
    assert_eq!((h.current().as_str(), h.shown(), h.file(LOOK_FILE).exists()), ("mine", None, false));

    // A mood that was there first steps aside, and is back after the skin.
    h.mood(&["last"]);
    assert_eq!(h.current(), MOOD_THEME);
    let mood = files(&h.root);
    h.ok(&["cozy"]);
    assert!(!h.file(LOOK_FILE).exists());
    h.ok(&["off"]);
    assert_eq!(files(&h.root), mood);
}

/// Runs the skin's settings file in Lua, where there is one, with these gaps set before it.
fn gaps_after(file: &Path, gaps: &str) -> Option<String> {
    let lua = ["lua5.4", "lua"].into_iter().find(|l| std::process::Command::new(l).arg("-v").output().is_ok())?;
    let script = format!(
        "local g = {gaps}\nhl = {{ plugin = {{}}, get_config = function() return g end, config = function(c) g = c.general.gaps_out end }}\n\
         dofile('{}')\nprint(string.format('%d %d %d %d', g.top, g.right, g.bottom, g.left))",
        file.display()
    );
    let out = std::process::Command::new(lua).args(["-e", &script]).output().unwrap();
    assert!(out.status.success(), "{}", String::from_utf8_lossy(&out.stderr));
    Some(String::from_utf8_lossy(&out.stdout).trim().to_string())
}

#[test]
fn a_skin_makes_room_above_the_windows_and_gives_it_back() {
    let h = Home::new("room");
    // An older skin's file, under its old name.
    std::fs::write(h.file("eggentic-skin.lua"), "-- old").unwrap();
    h.ok(&["cozy"]);
    assert!(!h.file("eggentic-skin.lua").exists());
    assert!(SKIN_FILE > "window-no-gaps.lua", "Omarchy loads it later, so it counts");
    if let Some(gaps) = gaps_after(&h.file(SKIN_FILE), "{ top = 0, right = 2, bottom = 1, left = 2 }") {
        assert_eq!(gaps, "36 2 1 2", "only the top changes");
        assert_eq!(gaps_after(&h.file(SKIN_FILE), "{ top = 50, right = 9, bottom = 9, left = 9 }").unwrap(), "50 9 9 9");
    }
    h.ok(&["off"]);
    assert!(!h.file(SKIN_FILE).exists());
}
