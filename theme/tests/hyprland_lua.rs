//! The `hyprland.lua` the wallpaper command writes, run by a real Lua against stand-ins for
//! Omarchy quattro's `hl.config` and `o.window` (`tests/lua/stub.lua`). On CI, Lua has to be
//! there (the workflow installs it); elsewhere the test says it was skipped.

use std::path::Path;
use std::process::Command;

use eggentic_theme::omarchy::{hyprland_lua, palette};
use eggentic_theme::{presets, readable};

fn lua() -> Option<&'static str> {
    ["lua5.4", "lua"].into_iter().find(|l| Command::new(l).arg("-v").output().is_ok_and(|o| o.status.success()))
}

#[test]
fn hyprland_lua_runs_and_asks_for_square_corners_and_the_accent_border() {
    let Some(lua) = lua() else {
        assert!(std::env::var_os("CI").is_none(), "Lua is needed on CI");
        println!("skipped: no Lua here");
        return;
    };
    let dir = std::env::temp_dir().join(format!("eggentic-lua-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let stub = Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/lua/stub.lua");
    let mut n = 0;
    for name in presets::names() {
        let raw = presets::preset(name).unwrap();
        if raw["dark"].as_bool() != Some(true) {
            continue;
        }
        let p = palette(&readable::readable(&raw).unwrap()).unwrap();
        let file = dir.join("hyprland.lua");
        std::fs::write(&file, hyprland_lua(&p)).unwrap();
        let out = Command::new(lua).arg(&stub).arg(&file).output().unwrap();
        let text = String::from_utf8_lossy(&out.stdout);
        assert!(out.status.success(), "{name}: {}{}", text, String::from_utf8_lossy(&out.stderr));
        assert!(text.contains(&format!("border {}", p.accent.hex())), "{name}: {text}");
        n += 1;
    }
    std::fs::remove_dir_all(&dir).unwrap();
    println!("hyprland.lua ran in {lua} for {n} dark presets");
    assert_eq!(n, 21);
}
