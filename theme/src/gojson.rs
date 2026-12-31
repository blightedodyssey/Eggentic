//! JSON text exactly as Go's `encoding/json` Encoder writes it with `SetEscapeHTML(false)`, the
//! `json` template function of the Go compiler. serde_json differs in ways that break byte parity:
//! it writes `1.0` where Go writes `1`, uses no exponent for 1e21, and leaves U+2028/U+2029 raw.
//! Numbers are taken as f64 because Go decodes every JSON number into float64.

use serde_json::Value;

/// Encodes `v` on one line with no trailing newline, keys sorted by bytes (Go sorts map keys).
pub fn encode(v: &Value) -> String {
    let mut out = String::new();
    write_value(&mut out, v);
    out
}

fn write_value(out: &mut String, v: &Value) {
    match v {
        Value::Null => out.push_str("null"),
        Value::Bool(b) => out.push_str(if *b { "true" } else { "false" }),
        Value::Number(n) => out.push_str(&float(n.as_f64().unwrap_or(0.0))),
        Value::String(s) => write_string(out, s, false),
        Value::Array(items) => {
            out.push('[');
            for (i, it) in items.iter().enumerate() {
                if i > 0 {
                    out.push(',');
                }
                write_value(out, it);
            }
            out.push(']');
        }
        Value::Object(map) => {
            let mut keys: Vec<&String> = map.keys().collect();
            keys.sort();
            out.push('{');
            for (i, k) in keys.into_iter().enumerate() {
                if i > 0 {
                    out.push(',');
                }
                write_string(out, k, false);
                out.push(':');
                write_value(out, &map[k]);
            }
            out.push('}');
        }
    }
}

/// Go's floatEncoder: shortest digits, plain notation unless |f| < 1e-6 or |f| >= 1e21, where it
/// uses `1e+21` / `1.5e-7` (an exponent of two or more digits for positive powers, none padded
/// for negative ones after Go's `e-09` to `e-9` clean-up).
pub fn float(f: f64) -> String {
    let abs = f.abs();
    if abs != 0.0 && !(1e-6..1e21).contains(&abs) {
        let s = format!("{f:e}"); // Rust: "1e21", "1.5e-7"
        return match s.split_once('e') {
            Some((m, e)) if e.starts_with('-') => format!("{m}e{e}"),
            Some((m, e)) => format!("{m}e+{e:0>2}"),
            None => s,
        };
    }
    format!("{f}") // Rust's Display is shortest round-trip with no exponent, like Go's 'f', -1
}

/// A JSON string literal as Go writes it; `html` also escapes `<`, `>` and `&` as `\u003c` and so
/// on, which `json.Marshal` and `json.MarshalIndent` do (the template encoder turns that off).
pub fn string(s: &str, html: bool) -> String {
    let mut out = String::with_capacity(s.len() + 2);
    write_string(&mut out, s, html);
    out
}

fn write_string(out: &mut String, s: &str, html: bool) {
    out.push('"');
    for c in s.chars() {
        match c {
            '"' => out.push_str("\\\""),
            '\\' => out.push_str("\\\\"),
            '\u{8}' => out.push_str("\\b"),
            '\u{c}' => out.push_str("\\f"),
            '\n' => out.push_str("\\n"),
            '\r' => out.push_str("\\r"),
            '\t' => out.push_str("\\t"),
            c if (c as u32) < 0x20 || c == '\u{2028}' || c == '\u{2029}' || (html && matches!(c, '<' | '>' | '&')) => {
                out.push_str(&format!("\\u{:04x}", c as u32))
            }
            c => out.push(c),
        }
    }
    out.push('"');
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    // Expected strings were printed by Go 1.27's encoding/json (Encoder, SetEscapeHTML(false)).
    #[test]
    fn matches_go_strings() {
        let v = json!("a\"b\\c\u{8}\u{c}\n\r\t\u{1}\u{1f}\u{7f}<>&\u{2028}\u{2029}é");
        assert_eq!(encode(&v), "\"a\\\"b\\\\c\\b\\f\\n\\r\\t\\u0001\\u001f\u{7f}<>&\\u2028\\u2029é\"");
    }

    #[test]
    fn matches_go_numbers_and_scalars() {
        let v = json!([0.16, 1.0, 1e21, 1e-7, 1.5e-7, 123456789e300, 0, 1e20, 0.000001, null, true]);
        assert_eq!(
            encode(&v),
            "[0.16,1,1e+21,1e-7,1.5e-7,1.23456789e+308,0,100000000000000000000,0.000001,null,true]"
        );
    }

    #[test]
    fn sorts_object_keys_by_bytes() {
        let v = json!({"b": 1.0, "a": [], "B": {}, "é": "x", "_": null});
        assert_eq!(encode(&v), r#"{"B":{},"_":null,"a":[],"b":1,"é":"x"}"#);
    }
}
