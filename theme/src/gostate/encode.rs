//! `json.MarshalIndent(v, "", "  ")` for the contracts types: struct fields in declaration order,
//! `omitempty` fields left out when empty, nil maps and slices as `null`, map keys sorted, strings
//! with `<`, `>` and `&` escaped, and every number in a carried-through block written as the
//! float64 Go decoded it into.

use std::collections::BTreeMap;

use serde_json::{Map, Value};

use super::{State, Theme, Wm};
use crate::gojson;

/// A JSON value laid out in Go's field order.
pub enum Node {
    Scalar(String),
    Array(Vec<Node>),
    Object(Vec<(String, Node)>),
}

impl Node {
    /// The value indented by two spaces per level, as `MarshalIndent` with no prefix writes it.
    pub fn indented(&self) -> String {
        let mut out = String::new();
        self.write(&mut out, 0);
        out
    }

    fn write(&self, out: &mut String, depth: usize) {
        let pad = |out: &mut String, d: usize| {
            out.push('\n');
            out.push_str(&"  ".repeat(d));
        };
        match self {
            Node::Scalar(s) => out.push_str(s),
            Node::Array(items) if items.is_empty() => out.push_str("[]"),
            Node::Object(fields) if fields.is_empty() => out.push_str("{}"),
            Node::Array(items) => {
                out.push('[');
                for (i, it) in items.iter().enumerate() {
                    if i > 0 {
                        out.push(',');
                    }
                    pad(out, depth + 1);
                    it.write(out, depth + 1);
                }
                pad(out, depth);
                out.push(']');
            }
            Node::Object(fields) => {
                out.push('{');
                for (i, (k, v)) in fields.iter().enumerate() {
                    if i > 0 {
                        out.push(',');
                    }
                    pad(out, depth + 1);
                    out.push_str(&gojson::string(k, true));
                    out.push_str(": ");
                    v.write(out, depth + 1);
                }
                pad(out, depth);
                out.push('}');
            }
        }
    }
}

/// A string as `json.Marshal` writes it.
pub fn string(v: &str) -> Node {
    Node::Scalar(gojson::string(v, true))
}

fn s(v: &str) -> Node {
    string(v)
}

fn int(v: i64) -> Node {
    Node::Scalar(v.to_string())
}

/// A float64 as `json.Marshal` writes it.
pub fn float(v: f64) -> Node {
    Node::Scalar(gojson::float(v))
}

fn boolean(v: bool) -> Node {
    Node::Scalar(v.to_string())
}

fn null() -> Node {
    Node::Scalar("null".into())
}

fn strings(v: &Option<Vec<String>>) -> Node {
    v.as_ref().map_or_else(null, |l| Node::Array(l.iter().map(|x| s(x)).collect()))
}

/// A decoded `any`: numbers are float64, object keys sorted.
pub fn any(v: &Value) -> Node {
    match v {
        Value::Null => null(),
        Value::Bool(b) => boolean(*b),
        Value::Number(n) => float(n.as_f64().unwrap_or(0.0)),
        Value::String(x) => s(x),
        Value::Array(a) => Node::Array(a.iter().map(any).collect()),
        Value::Object(m) => any_map(m),
    }
}

fn any_map(m: &Map<String, Value>) -> Node {
    let mut keys: Vec<&String> = m.keys().collect();
    keys.sort();
    Node::Object(keys.into_iter().map(|k| (k.clone(), any(&m[k]))).collect())
}

fn map<T>(m: &BTreeMap<String, T>, f: impl Fn(&T) -> Node) -> Node {
    // BTreeMap<String> iterates in byte order, which is Go's sort.Strings order.
    Node::Object(m.iter().map(|(k, v)| (k.clone(), f(v))).collect())
}

/// A `contracts.Theme` in field order.
pub fn theme(t: &Theme) -> Node {
    let sem = &t.semantic;
    let g = &t.geometry;
    let m = &t.motion;
    Node::Object(vec![
        ("name".into(), s(&t.name)),
        ("dark".into(), boolean(t.dark)),
        ("ansi".into(), Node::Array(t.ansi.iter().map(|x| s(x)).collect())),
        (
            "semantic".into(),
            Node::Object(vec![
                ("bg_base".into(), s(&sem.bg_base)),
                ("bg_surface".into(), s(&sem.bg_surface)),
                ("bg_glass".into(), s(&sem.bg_glass)),
                ("fg_primary".into(), s(&sem.fg_primary)),
                ("fg_muted".into(), s(&sem.fg_muted)),
                ("accent_primary".into(), s(&sem.accent_primary)),
                ("accent_secondary".into(), s(&sem.accent_secondary)),
                ("border_active".into(), strings(&sem.border_active)),
                ("border_inactive".into(), s(&sem.border_inactive)),
                ("border_glass".into(), s(&sem.border_glass)),
            ]),
        ),
        (
            "geometry".into(),
            Node::Object(vec![
                ("gaps_inner".into(), int(g.gaps_inner)),
                ("gaps_outer".into(), int(g.gaps_outer)),
                ("bar_edge_gap".into(), int(g.bar_edge_gap)),
                ("bar_dot_gap".into(), int(g.bar_dot_gap)),
                ("bar_height".into(), int(g.bar_height)),
                ("bar_radius".into(), int(g.bar_radius)),
                ("border_width".into(), int(g.border_width)),
                ("corner_radius".into(), int(g.corner_radius)),
                ("border_angle_deg".into(), int(g.border_angle_deg)),
            ]),
        ),
        (
            "motion".into(),
            Node::Object(vec![
                ("anim_duration_ms".into(), int(m.anim_duration_ms)),
                ("anim_bezier".into(), Node::Array(m.anim_bezier.iter().map(|x| float(*x)).collect())),
                ("anim_fps".into(), int(m.anim_fps)),
                ("wm_easing".into(), s(&m.wm_easing)),
                ("workspace_duration_ms".into(), int(m.workspace_duration_ms)),
            ]),
        ),
        ("opacity_active".into(), float(t.opacity_active)),
        ("opacity_inactive".into(), float(t.opacity_inactive)),
        ("opacity_shell".into(), float(t.opacity_shell)),
        (
            "font".into(),
            Node::Object(vec![
                ("family".into(), s(&t.font.family)),
                ("mono".into(), s(&t.font.mono)),
                ("size".into(), int(t.font.size)),
            ]),
        ),
    ])
}

fn wm(w: &Wm) -> Node {
    let mut f = vec![
        ("layouts".into(), w.layouts.as_ref().map_or_else(null, |l| map(l, |v| s(v)))),
        ("float_exes".into(), strings(&w.float_exes)),
        ("pins".into(), w.pins.as_ref().map_or_else(null, |p| map(p, strings))),
    ];
    if !w.corners.is_empty() {
        f.push(("corners".into(), s(&w.corners)));
    }
    Node::Object(f)
}

/// A `contracts.State` in field order.
pub fn state(st: &State) -> Node {
    let mut f: Vec<(String, Node)> = Vec::new();
    if !st.schema.is_empty() {
        f.push(("$schema".into(), s(&st.schema)));
    }
    f.push(("version".into(), int(st.version)));
    f.push(("theme".into(), theme(&st.theme)));
    let mut wp = vec![("path".into(), s(&st.wallpaper.path))];
    if !st.wallpaper.folder.is_empty() {
        wp.push(("folder".into(), s(&st.wallpaper.folder)));
    }
    if st.wallpaper.live {
        wp.push(("live".into(), boolean(true)));
    }
    f.push(("wallpaper".into(), Node::Object(wp)));
    if let Some(w) = &st.wm {
        f.push(("wm".into(), wm(w)));
    }
    // omitempty drops nil and empty maps and slices alike.
    if let Some(e) = st.engines.as_ref().filter(|e| !e.is_empty()) {
        f.push(("engines".into(), map(e, |v| s(v))));
    }
    if let Some(o) = st.overlays.as_ref().filter(|o| !o.is_empty()) {
        f.push(("overlays".into(), map(o, |v| boolean(*v))));
    }
    if let Some(k) = st.keybinds.as_ref().filter(|k| !k.is_empty()) {
        f.push(("keybinds".into(), any_map(k)));
    }
    if let Some(r) = st.rules.as_ref().filter(|r| !r.is_empty()) {
        f.push(("rules".into(), Node::Array(r.iter().map(any).collect())));
    }
    for (k, m) in [("exclusions", st.exclusions.as_ref()), ("bar", st.bar.as_ref())] {
        if let Some(m) = m.filter(|m| !m.is_empty()) {
            f.push((k.into(), any_map(m)));
        }
    }
    if let Some(r) = st.dwm_rules.as_ref().filter(|r| !r.is_empty()) {
        f.push(("dwm_rules".into(), Node::Array(r.iter().map(any).collect())));
    }
    Node::Object(f)
}
