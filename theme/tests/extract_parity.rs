//! Wallpaper extraction parity with Go (ticket 10, S10.5). The four PNGs and `expected.json` were
//! written by the retired Go compiler (generated images, not photos); the PNGs are fixed inputs
//! now, and `WAIFER_WRITE_FIXTURES=1` rewrites `expected.json` from the Rust output after a
//! deliberate change to extraction or theme derivation. Every swatch, weight and theme token must
//! match exactly.

mod common;

use std::path::Path;

use serde_json::{json, Value};
use eggentic_theme::gostate::decode_theme;
use eggentic_theme::gostate::encode::{self, Node};
use eggentic_theme::{extract::extract_swatches, gojson, wallpaper::from_swatches};

#[test]
fn swatches_and_themes_match_go_for_every_fixture() {
    let dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures/extract");
    let expected: Value = serde_json::from_str(&std::fs::read_to_string(dir.join("expected.json")).unwrap()).unwrap();
    let cases = expected.as_object().unwrap();
    assert_eq!(cases.len(), 4, "fixture count changed: update this test");
    let mut written: Vec<(String, Node)> = Vec::new();
    for (name, want) in cases {
        let img = eggentic_theme::decode::decode_file(&dir.join(format!("{name}.png"))).unwrap();
        let sw = extract_swatches(img.width, img.height, &img.rgba, 8);
        let got_sw: Vec<Value> = sw.iter().map(|s| json!({"color": s.color.hex(), "weight": s.weight})).collect();
        if common::writing() {
            // Go's caseJSON: swatches ({color, weight}), then the dark and light themes.
            let swatches =
                sw.iter().map(|s| Node::Object(vec![("color".into(), encode::string(&s.color.hex())), ("weight".into(), encode::float(s.weight))]));
            let theme = |dark| encode::theme(&decode_theme(&from_swatches(&sw, dark).unwrap().to_string()).unwrap());
            let fields = vec![("swatches".into(), Node::Array(swatches.collect())), ("dark".into(), theme(true)), ("light".into(), theme(false))];
            written.push((name.clone(), Node::Object(fields)));
            continue;
        }
        // gojson writes numbers as Go does, so 1 and 1.0 compare equal and key order is fixed.
        assert_eq!(gojson::encode(&json!(got_sw)), gojson::encode(&want["swatches"]), "{name} swatches");
        for (key, dark) in [("dark", true), ("light", false)] {
            let th = from_swatches(&sw, dark).unwrap();
            assert_eq!(gojson::encode(&th), gojson::encode(&want[key]), "{name} {key} theme");
        }
    }
    if common::writing() {
        // serde_json's map is sorted, as Go's map keys are when marshalled.
        std::fs::write(dir.join("expected.json"), Node::Object(written).indented() + "\n").unwrap();
    }
}
