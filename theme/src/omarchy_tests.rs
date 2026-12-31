use super::*;

fn tmp(tag: &str) -> PathBuf {
    let d = std::env::temp_dir().join(format!("eggentic-omarchy-{tag}-{}", std::process::id()));
    let _ = std::fs::remove_dir_all(&d);
    std::fs::create_dir_all(&d).unwrap();
    d
}

fn gradient(path: &Path) {
    let img = image::RgbaImage::from_fn(320, 180, |x, y| image::Rgba([(x * 255 / 319) as u8, 40, (y * 255 / 179) as u8, 255]));
    img.save(path).unwrap();
}

#[test]
fn writes_a_complete_dark_theme_folder() {
    let d = tmp("folder");
    let wp = d.join("Sunset Over Hills.png");
    gradient(&wp);
    let tpl = d.join("picker.css.tpl");
    std::fs::write(&tpl, "@define-color accent {{ accent }};\n.card { border-radius: 5px; color: rgb({{ background_rgb }}); }\n.x { border: solid 2px #{{ color8_strip }}; }\n").unwrap();
    let out = d.join(slug(&wp));
    let w = write(&wp, &out, &Options::default(), false, Some(&tpl)).unwrap();
    assert_eq!(out.file_name().unwrap(), "sunset-over-hills");
    for f in ["colors.toml", "hyprland.conf", "hyprland-preview-share-picker.css", "preview.png", "backgrounds/Sunset Over Hills.png"] {
        assert!(out.join(f).is_file(), "{f} written");
    }
    assert!(!out.join("light.mode").exists(), "dark only");
    let colors = std::fs::read_to_string(out.join("colors.toml")).unwrap();
    let keys: Vec<&str> = colors.lines().filter(|l| !l.is_empty()).map(|l| l.split(" = ").next().unwrap()).collect();
    let mut want = vec!["accent", "cursor", "foreground", "background", "selection_foreground", "selection_background"];
    let ansi: Vec<String> = (0..16).map(|i| format!("color{i}")).collect();
    want.extend(ansi.iter().map(String::as_str));
    assert_eq!(keys, want);
    assert!(w.lowest_text >= TEXT_MIN, "{}", w.lowest_text);
    assert!(w.color8 >= crate::readable::DIM_MIN, "{}", w.color8);
    let css = std::fs::read_to_string(out.join("hyprland-preview-share-picker.css")).unwrap();
    assert!(css.contains("border-radius: 0;") && !css.contains("5px") && !css.contains("{{"), "{css}");
    assert!(css.contains(&format!("@define-color accent {};", w.palette.accent.hex())));
    assert!(std::fs::read_to_string(out.join("hyprland.conf")).unwrap().contains("rounding = 0"));
    let p = image::open(out.join("preview.png")).unwrap();
    assert_eq!((p.width(), p.height()), (1800, 1012));
    assert!(ratio(w.palette.selection_foreground, w.palette.selection_background) >= TEXT_MIN);

    assert!(write(&wp, &out, &Options::default(), false, None).unwrap_err().contains("--force"), "a full folder is refused");
    let again = write(&wp, &out, &Options::default(), true, None).unwrap();
    assert_eq!(again.notes.len(), 1, "the missing picker template is reported");
    std::fs::remove_dir_all(&d).unwrap();
}

#[test]
fn every_mode_and_every_dark_preset_writes_readable_colours() {
    let img = RgbaImage { width: 2, height: 1, rgba: vec![30, 60, 120, 255, 200, 120, 40, 255] };
    for mode in Mode::ALL {
        let t = theme_for(&img, &Options { mode, ..Options::default() }).unwrap();
        assert_eq!(faint(&t).unwrap(), Vec::new(), "{}", mode.name());
    }
    let mut dark = 0;
    for name in presets::names() {
        let opts = Options { preset: Some(name.to_string()), ..Options::default() };
        match theme_for(&img, &opts) {
            Ok(t) => {
                dark += 1;
                assert_eq!(faint(&t).unwrap(), Vec::new(), "{name}");
            }
            Err(e) => assert!(e.contains("light theme"), "{name}: {e}"),
        }
    }
    assert_eq!(presets::names().len(), 26);
    assert_eq!(dark, 21, "21 of the 26 presets are dark");
}

#[test]
fn square_corners_rewrites_every_radius() {
    assert_eq!(square_corners("a { border-radius: 5px; } b{border-radius:1em 2em;}"), "a { border-radius: 0; } b{border-radius: 0;}");
    assert_eq!(square_corners("none here"), "none here");
}

#[test]
fn the_picker_template_is_found_under_omarchy_path_then_home() {
    let d = tmp("find");
    let (a, b) = (d.join("a"), d.join("b"));
    let place = |root: &Path| {
        let p = root.join(SHARE_PICKER_TEMPLATE);
        std::fs::create_dir_all(p.parent().unwrap()).unwrap();
        std::fs::write(&p, "x").unwrap();
        p
    };
    let in_b = place(&b.join(".local/share/omarchy"));
    let env = |pairs: &[(&str, &Path)]| Env::from_vars(pairs.iter().map(|(k, v)| (k.to_string(), v.as_os_str().to_owned())));
    assert_eq!(find_share_picker_template(&env(&[("HOME", &b)])), Some(in_b.clone()));
    let in_a = place(&a);
    assert_eq!(find_share_picker_template(&env(&[("HOME", &b), ("OMARCHY_PATH", &a)])), Some(in_a));
    assert_eq!(find_share_picker_template(&env(&[("HOME", &d)])), None);
    std::fs::remove_dir_all(&d).unwrap();
}

#[test]
fn slugs_follow_omarchy_folder_names() {
    assert_eq!(slug(Path::new("/x/Tokyo Night 2.JPG")), "tokyo-night-2");
    assert_eq!(slug(Path::new("___.png")), "wallpaper");
}

#[test]
fn a_windows_drive_folder_is_refused_on_linux_too() {
    let d = tmp("drive");
    let wp = d.join("w.png");
    gradient(&wp);
    for out in ["C:\\x", "c:/themes/x"] {
        let e = write(&wp, Path::new(out), &Options::default(), true, None).unwrap_err();
        assert!(e.contains("Windows drive path"), "{out}: {e}");
        assert!(!Path::new(out).exists(), "{out} was not created");
    }
    assert!(!is_drive_path(Path::new("themes/c:x")) && !is_drive_path(Path::new("/tmp/C:")));
    std::fs::remove_dir_all(&d).unwrap();
}
