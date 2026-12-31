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
    for f in ["colors.toml", "hyprland.lua", "hyprland.conf", "hyprland-preview-share-picker.css", "preview.png", "backgrounds/Sunset Over Hills.png"] {
        assert!(out.join(f).is_file(), "{f} written");
    }
    assert!(!out.join("light.mode").exists(), "dark only");
    let colors = std::fs::read_to_string(out.join("colors.toml")).unwrap();
    let keys: Vec<&str> = colors.lines().filter(|l| !l.is_empty() && !l.starts_with('#')).map(|l| l.split(" = ").next().unwrap()).collect();
    let mut want = vec!["mode", "accent", "selection", "muted", "background", "foreground", "bright_foreground"];
    want.extend(["red", "green", "yellow", "blue", "magenta", "cyan"]);
    want.extend(["bright_red", "bright_green", "bright_yellow", "bright_blue", "bright_magenta", "bright_cyan"]);
    want.extend(["accent", "cursor", "foreground", "background", "selection_foreground", "selection_background"]);
    let ansi: Vec<String> = (0..16).map(|i| format!("color{i}")).collect();
    want.extend(ansi.iter().map(String::as_str));
    assert_eq!(keys, want);
    assert!(w.lowest_text >= TEXT_MIN, "{}", w.lowest_text);
    assert!(w.color8 >= crate::readable::DIM_MIN, "{}", w.color8);
    let css = std::fs::read_to_string(out.join("hyprland-preview-share-picker.css")).unwrap();
    assert!(css.contains("border-radius: 0;") && !css.contains("5px") && !css.contains("{{"), "{css}");
    assert!(css.contains(&format!("@define-color accent {};", w.palette.accent.hex())));
    assert!(std::fs::read_to_string(out.join("hyprland.conf")).unwrap().contains("rounding = 0"));
    let lua = std::fs::read_to_string(out.join("hyprland.lua")).unwrap();
    assert!(lua.contains("rounding = 0,") && lua.contains("o.window({ tag = \"pop\" }, { rounding = 0 })"), "{lua}");
    assert!(lua.contains(&format!("local active_border_color = \"{}\"", w.palette.accent.hex())), "{lua}");
    // Read back the way Omarchy quattro reads it, the colours are the ones written.
    let back = crate::omarchy_colors::palette_from_toml(&colors, false).unwrap();
    assert_eq!(back, as_omarchy_shows(&w.palette));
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

#[test]
fn colors_toml_reads_back_by_name_and_by_number() {
    let img = RgbaImage { width: 2, height: 1, rgba: vec![30, 60, 120, 255, 200, 120, 40, 255] };
    let pal = palette(&theme_for(&img, &Options::default()).unwrap()).unwrap();
    let text = colors_toml(&pal);
    // Quattro: its own resolver, names first.
    assert_eq!(crate::omarchy_colors::palette_from_toml(&text, false).unwrap(), as_omarchy_shows(&pal));
    // Each name says the same colour as its old number.
    let pairs: std::collections::HashMap<String, String> = crate::omarchy_colors::parse(&text).into_iter().collect();
    for (name, n) in NAMED {
        assert_eq!(pairs[name], pairs[&format!("color{n}")], "{name}");
    }
    assert_eq!(pairs["muted"], pairs["color8"]);
    assert_eq!(pairs["selection"], pairs["selection_background"]);
    assert_eq!(pairs["bright_foreground"], pairs["cursor"]);
    // 3.x: only the old keys, which are all there with the palette's own colours.
    for (k, c) in pal.entries() {
        assert_eq!(pairs[&k], c.hex(), "{k}");
    }
}

#[test]
fn the_share_picker_template_of_quattro_is_filled_from_the_whole_palette() {
    let img = RgbaImage { width: 2, height: 1, rgba: vec![30, 60, 120, 255, 200, 120, 40, 255] };
    let pal = palette(&theme_for(&img, &Options::default()).unwrap()).unwrap();
    // The placeholders quattro's template has, and a mix.
    let tpl = "@define-color a {{ accent }};\n.x { color: {{ muted }}; background: {{ lighter_background }}; border-color: {{ bright_blue }}; border-radius: 5px; }\n.y { color: {{ mix background foreground 15% }}; }\n";
    let css = render_template(tpl, &pal).unwrap();
    assert!(!css.contains("{{") && !css.contains("5px"), "{css}");
    assert!(css.contains(&format!("color: {};", pal.colors[8].hex())), "muted is colour 8: {css}");
    assert!(css.contains(&format!("border-color: {};", pal.colors[12].hex())), "bright_blue is colour 12: {css}");
    assert!(css.contains(&format!("background: {};", pal.background.hex())), "lighter_background falls back to the background: {css}");
    let e = render_template("a {{ hypr_gradient x accent }}", &pal).unwrap_err();
    assert!(e.contains("hypr_gradient"), "{e}");
}
