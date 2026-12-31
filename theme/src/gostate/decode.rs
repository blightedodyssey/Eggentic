//! Go's `json.Unmarshal` into the contracts types. A JSON null leaves a field at its zero value,
//! names match exactly or else ignoring case, unknown keys are dropped, arrays fill a fixed-size
//! array from the front, and the first type mismatch is reported as Go reports it, for example
//! `json: cannot unmarshal string into Go struct field State.theme.name of type string`.
//!
//! Go reports the first mismatch in document order; serde_json keeps object keys sorted, so with
//! two mismatches in one object the one named can differ. A number rejected for an int field is
//! quoted as written (`1e0`), as Go does, by looking it up in the original text.

use std::collections::BTreeMap;

use serde_json::{Map, Value};

use super::{Font, Geometry, Motion, Semantic, State, Theme, Wallpaper, Wm};
use crate::gojson;

/// Decodes `state.json` text.
pub fn decode_state(text: &str) -> Result<State, String> {
    let v: Value = serde_json::from_str(text).map_err(|e| e.to_string())?;
    let mut d = Dec { root: "State", text, err: None };
    let s = match &v {
        Value::Null => State::default(),
        Value::Object(m) => d.state(m),
        other => return Err(format!("json: cannot unmarshal {} into Go value of type contracts.State", what(other))),
    };
    d.err.map_or(Ok(s), Err)
}

/// Decodes a theme file (a bare theme object, as `LoadCustom` read it).
pub fn decode_theme(text: &str) -> Result<Theme, String> {
    let v: Value = serde_json::from_str(text).map_err(|e| e.to_string())?;
    let mut d = Dec { root: "Theme", text, err: None };
    let t = match &v {
        Value::Null => Theme::default(),
        Value::Object(m) => d.theme_fields(m, ""),
        other => return Err(format!("json: cannot unmarshal {} into Go value of type contracts.Theme", what(other))),
    };
    d.err.map_or(Ok(t), Err)
}

fn what(v: &Value) -> &'static str {
    match v {
        Value::Null => "null",
        Value::Bool(_) => "bool",
        Value::Number(_) => "number",
        Value::String(_) => "string",
        Value::Array(_) => "array",
        Value::Object(_) => "object",
    }
}

/// A key's value: the exact name first, else the first key equal to it ignoring case.
fn get<'a>(m: &'a Map<String, Value>, key: &str) -> Option<&'a Value> {
    m.get(key).or_else(|| m.iter().find(|(k, _)| k.eq_ignore_ascii_case(key)).map(|(_, v)| v))
}

fn join(path: &str, key: &str) -> String {
    if path.is_empty() { key.to_string() } else { format!("{path}.{key}") }
}

struct Dec<'a> {
    root: &'static str,
    text: &'a str,
    err: Option<String>,
}

impl Dec<'_> {
    /// Records the first mismatch. `element` is a slice or array element (or a map's slice
    /// value), which Go names without "Go struct field".
    fn fail(&mut self, found: String, path: &str, ty: &str, element: bool) {
        if self.err.is_some() {
            return;
        }
        let place = if element { format!("{}.{path}", self.root) } else { format!("Go struct field {}.{path}", self.root) };
        self.err = Some(format!("json: cannot unmarshal {found} into {place} of type {ty}"));
    }

    fn string(&mut self, v: Option<&Value>, path: &str, element: bool) -> String {
        match v {
            None | Some(Value::Null) => String::new(),
            Some(Value::String(s)) => s.clone(),
            Some(o) => {
                self.fail(what(o).into(), path, "string", element);
                String::new()
            }
        }
    }

    fn int(&mut self, v: Option<&Value>, path: &str) -> i64 {
        match v {
            None | Some(Value::Null) => 0,
            Some(Value::Number(n)) => match n.as_i64() {
                Some(i) => i,
                None => {
                    let keys: Vec<&str> = path.split('.').collect();
                    let text = super::literal::number_at(self.text, &keys)
                        .unwrap_or_else(|| gojson::float(n.as_f64().unwrap_or(0.0)));
                    self.fail(format!("number {text}"), path, "int", false);
                    0
                }
            },
            Some(o) => {
                self.fail(what(o).into(), path, "int", false);
                0
            }
        }
    }

    fn float(&mut self, v: Option<&Value>, path: &str, element: bool) -> f64 {
        match v {
            None | Some(Value::Null) => 0.0,
            Some(Value::Number(n)) => n.as_f64().unwrap_or(0.0),
            Some(o) => {
                self.fail(what(o).into(), path, "float64", element);
                0.0
            }
        }
    }

    fn boolean(&mut self, v: Option<&Value>, path: &str) -> bool {
        match v {
            None | Some(Value::Null) => false,
            Some(Value::Bool(b)) => *b,
            Some(o) => {
                self.fail(what(o).into(), path, "bool", false);
                false
            }
        }
    }

    /// An object field, or `None` for a missing or null one (Go leaves the zero value).
    fn object<'a>(&mut self, v: Option<&'a Value>, path: &str, ty: &str) -> Option<&'a Map<String, Value>> {
        match v {
            None | Some(Value::Null) => None,
            Some(Value::Object(m)) => Some(m),
            Some(o) => {
                self.fail(what(o).into(), path, ty, false);
                None
            }
        }
    }

    fn array<'a>(&mut self, v: Option<&'a Value>, path: &str, ty: &str, element: bool) -> Option<&'a Vec<Value>> {
        match v {
            None | Some(Value::Null) => None,
            Some(Value::Array(a)) => Some(a),
            Some(o) => {
                self.fail(what(o).into(), path, ty, element);
                None
            }
        }
    }

    fn strings(&mut self, v: Option<&Value>, path: &str, element: bool) -> Option<Vec<String>> {
        let a = self.array(v, path, "[]string", element)?;
        Some(a.iter().enumerate().map(|(i, e)| self.string(Some(e), &format!("{path}.{i}"), true)).collect())
    }

    fn state(&mut self, m: &Map<String, Value>) -> State {
        let mut s = State {
            schema: self.string(get(m, "$schema"), "$schema", false),
            version: self.int(get(m, "version"), "version"),
            ..State::default()
        };
        if let Some(t) = self.object(get(m, "theme"), "theme", "contracts.Theme") {
            s.theme = self.theme_fields(t, "theme");
        }
        if let Some(w) = self.object(get(m, "wallpaper"), "wallpaper", "contracts.Wallpaper") {
            s.wallpaper = Wallpaper {
                path: self.string(get(w, "path"), "wallpaper.path", false),
                folder: self.string(get(w, "folder"), "wallpaper.folder", false),
                live: self.boolean(get(w, "live"), "wallpaper.live"),
            };
        }
        if let Some(w) = self.object(get(m, "wm"), "wm", "contracts.WM") {
            s.wm = Some(self.wm(w));
        }
        s.engines = self.object(get(m, "engines"), "engines", "map[string]string").map(|e| {
            e.iter().map(|(k, v)| (k.clone(), self.string(Some(v), &format!("engines.{k}"), false))).collect()
        });
        s.overlays = self.object(get(m, "overlays"), "overlays", "map[string]bool").map(|o| {
            o.iter().map(|(k, v)| (k.clone(), self.boolean(Some(v), &format!("overlays.{k}")))).collect()
        });
        let any_map = "map[string]interface {}";
        s.keybinds = self.object(get(m, "keybinds"), "keybinds", any_map).cloned();
        s.rules = self.array(get(m, "rules"), "rules", "[]interface {}", false).cloned();
        s.exclusions = self.object(get(m, "exclusions"), "exclusions", any_map).cloned();
        s.bar = self.object(get(m, "bar"), "bar", any_map).cloned();
        s.dwm_rules = self.array(get(m, "dwm_rules"), "dwm_rules", "[]interface {}", false).cloned();
        s
    }

    fn wm(&mut self, w: &Map<String, Value>) -> Wm {
        let layouts = self.object(get(w, "layouts"), "wm.layouts", "map[string]string").map(|l| {
            l.iter().map(|(k, v)| (k.clone(), self.string(Some(v), &format!("wm.layouts.{k}"), false))).collect()
        });
        let float_exes = self.strings(get(w, "float_exes"), "wm.float_exes", false);
        let pins = self.object(get(w, "pins"), "wm.pins", "map[string][]string").map(|p| {
            p.iter().map(|(k, v)| (k.clone(), self.strings(Some(v), &format!("wm.pins.{k}"), true))).collect::<BTreeMap<_, _>>()
        });
        Wm { layouts, float_exes, pins, corners: self.string(get(w, "corners"), "wm.corners", false) }
    }

    /// The theme's fields from object `t`; `path` is where it sits ("theme", or "" for a bare one).
    fn theme_fields(&mut self, t: &Map<String, Value>, path: &str) -> Theme {
        let p = |k: &str| join(path, k);
        let mut th = Theme { name: self.string(get(t, "name"), &p("name"), false), ..Theme::default() };
        th.dark = self.boolean(get(t, "dark"), &p("dark"));
        if let Some(a) = self.array(get(t, "ansi"), &p("ansi"), "[16]string", false) {
            for (i, e) in a.iter().take(16).enumerate() {
                th.ansi[i] = self.string(Some(e), &format!("{}.{i}", p("ansi")), true);
            }
        }
        if let Some(s) = self.object(get(t, "semantic"), &p("semantic"), "contracts.Semantic") {
            let sp = |k: &str| format!("{}.{k}", p("semantic"));
            th.semantic = Semantic {
                bg_base: self.string(get(s, "bg_base"), &sp("bg_base"), false),
                bg_surface: self.string(get(s, "bg_surface"), &sp("bg_surface"), false),
                bg_glass: self.string(get(s, "bg_glass"), &sp("bg_glass"), false),
                fg_primary: self.string(get(s, "fg_primary"), &sp("fg_primary"), false),
                fg_muted: self.string(get(s, "fg_muted"), &sp("fg_muted"), false),
                accent_primary: self.string(get(s, "accent_primary"), &sp("accent_primary"), false),
                accent_secondary: self.string(get(s, "accent_secondary"), &sp("accent_secondary"), false),
                border_active: self.strings(get(s, "border_active"), &sp("border_active"), false),
                border_inactive: self.string(get(s, "border_inactive"), &sp("border_inactive"), false),
                border_glass: self.string(get(s, "border_glass"), &sp("border_glass"), false),
            };
        }
        if let Some(g) = self.object(get(t, "geometry"), &p("geometry"), "contracts.Geometry") {
            let mut int = |k: &str| self.int(get(g, k), &format!("{}.{k}", p("geometry")));
            th.geometry = Geometry {
                gaps_inner: int("gaps_inner"),
                gaps_outer: int("gaps_outer"),
                bar_edge_gap: int("bar_edge_gap"),
                bar_dot_gap: int("bar_dot_gap"),
                bar_height: int("bar_height"),
                bar_radius: int("bar_radius"),
                border_width: int("border_width"),
                corner_radius: int("corner_radius"),
                border_angle_deg: int("border_angle_deg"),
            };
        }
        if let Some(m) = self.object(get(t, "motion"), &p("motion"), "contracts.Motion") {
            let mp = |k: &str| format!("{}.{k}", p("motion"));
            let mut bezier = [0.0; 4];
            if let Some(a) = self.array(get(m, "anim_bezier"), &mp("anim_bezier"), "[4]float64", false) {
                for (i, e) in a.iter().take(4).enumerate() {
                    bezier[i] = self.float(Some(e), &format!("{}.{i}", mp("anim_bezier")), true);
                }
            }
            th.motion = Motion {
                anim_duration_ms: self.int(get(m, "anim_duration_ms"), &mp("anim_duration_ms")),
                anim_bezier: bezier,
                anim_fps: self.int(get(m, "anim_fps"), &mp("anim_fps")),
                wm_easing: self.string(get(m, "wm_easing"), &mp("wm_easing"), false),
                workspace_duration_ms: self.int(get(m, "workspace_duration_ms"), &mp("workspace_duration_ms")),
            };
        }
        th.opacity_active = self.float(get(t, "opacity_active"), &p("opacity_active"), false);
        th.opacity_inactive = self.float(get(t, "opacity_inactive"), &p("opacity_inactive"), false);
        th.opacity_shell = self.float(get(t, "opacity_shell"), &p("opacity_shell"), false);
        if let Some(f) = self.object(get(t, "font"), &p("font"), "contracts.Font") {
            th.font = Font {
                family: self.string(get(f, "family"), &format!("{}.family", p("font")), false),
                mono: self.string(get(f, "mono"), &format!("{}.mono", p("font")), false),
                size: self.int(get(f, "size"), &format!("{}.size", p("font"))),
            };
        }
        th
    }
}
