//! The short list of values a mood is made of. An agent fills them in; nothing else it says is
//! used. Every value is checked against a fixed range or a fixed list, and a value outside it is
//! refused, not bent to fit: a mood is either taken as it was given or not at all.

use serde_json::{json, Map, Value};

/// Fixed ranges. They are also what the agent is told (see `agent::prompt`).
pub const SATURATION: (f64, f64) = (-1.0, 1.0);
pub const CONTRAST: (f64, f64) = (-1.0, 1.0);
/// HSL lightness of the background. Dark only: 0.04 is near black, 0.30 a mid grey-ish dark.
pub const BACKGROUND_LIGHTNESS: (f64, f64) = (0.04, 0.30);
/// The lightest any text colour may start out. Readability can still lift a colour past it.
pub const TEXT_LIGHTNESS_MAX: (f64, f64) = (0.70, 0.97);
pub const GAPS_IN: (u64, u64) = (0, 10);
pub const GAPS_OUT: (u64, u64) = (0, 20);
pub const BORDER_SIZE: (u64, u64) = (1, 4);

pub const MOVEMENTS: [&str; 3] = ["still", "calm", "lively"];
pub const TILES: [&str; 3] = ["keep", "tiling", "scrolling"];
/// A plain choice for the egg (job 5) to read later: how much the creatures do.
pub const CREATURES: [&str; 5] = ["none", "sleepy", "calm", "playful", "bold"];

#[derive(Debug, Clone, PartialEq)]
pub struct Colors {
    /// -1 greyer .. 1 more colourful.
    pub saturation: f64,
    /// -1 softer .. 1 more separation between background and text.
    pub contrast: f64,
    pub background_lightness: f64,
    pub text_lightness_max: f64,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Spacing {
    pub gaps_in: u64,
    pub gaps_out: u64,
    pub border_size: u64,
}

#[derive(Debug, Clone, PartialEq)]
pub struct Mood {
    pub colors: Colors,
    pub spacing: Spacing,
    pub movement: String,
    pub tiles: String,
    pub creatures: String,
}

fn object<'a>(v: &'a Value, what: &str, keys: &[&str]) -> Result<&'a Map<String, Value>, String> {
    let o = v.as_object().ok_or_else(|| format!("{what} must be an object"))?;
    for k in o.keys() {
        if !keys.contains(&k.as_str()) {
            return Err(format!("{what} has a value that is not on the list: {k:?}"));
        }
    }
    for k in keys {
        if !o.contains_key(*k) {
            return Err(format!("{what}.{k} is missing"));
        }
    }
    Ok(o)
}

fn number(o: &Map<String, Value>, what: &str, key: &str, (lo, hi): (f64, f64)) -> Result<f64, String> {
    let n = o[key].as_f64().filter(|n| n.is_finite()).ok_or_else(|| format!("{what}.{key} must be a number"))?;
    if n < lo || n > hi {
        return Err(format!("{what}.{key} is {n}, outside {lo}..{hi}"));
    }
    Ok(n)
}

fn whole(o: &Map<String, Value>, what: &str, key: &str, (lo, hi): (u64, u64)) -> Result<u64, String> {
    let n = o[key].as_u64().ok_or_else(|| format!("{what}.{key} must be a whole number"))?;
    if n < lo || n > hi {
        return Err(format!("{what}.{key} is {n}, outside {lo}..{hi}"));
    }
    Ok(n)
}

fn choice(v: &Value, key: &str, list: &[&str]) -> Result<String, String> {
    let s = v[key].as_str().ok_or_else(|| format!("{key} must be one of {}", list.join(", ")))?;
    if !list.contains(&s) {
        return Err(format!("{key} is {s:?}; it must be one of {}", list.join(", ")));
    }
    Ok(s.to_string())
}

impl Mood {
    /// Checks a JSON object against the list. Unknown keys, missing keys, wrong types and values
    /// outside their range are all refused.
    pub fn from_json(v: &Value) -> Result<Mood, String> {
        object(v, "the mood", &["colors", "spacing", "movement", "tiles", "creatures"])?;
        let c = object(&v["colors"], "colors", &["saturation", "contrast", "background_lightness", "text_lightness_max"])?;
        let s = object(&v["spacing"], "spacing", &["gaps_in", "gaps_out", "border_size"])?;
        Ok(Mood {
            colors: Colors {
                saturation: number(c, "colors", "saturation", SATURATION)?,
                contrast: number(c, "colors", "contrast", CONTRAST)?,
                background_lightness: number(c, "colors", "background_lightness", BACKGROUND_LIGHTNESS)?,
                text_lightness_max: number(c, "colors", "text_lightness_max", TEXT_LIGHTNESS_MAX)?,
            },
            spacing: Spacing {
                gaps_in: whole(s, "spacing", "gaps_in", GAPS_IN)?,
                gaps_out: whole(s, "spacing", "gaps_out", GAPS_OUT)?,
                border_size: whole(s, "spacing", "border_size", BORDER_SIZE)?,
            },
            movement: choice(v, "movement", &MOVEMENTS)?,
            tiles: choice(v, "tiles", &TILES)?,
            creatures: choice(v, "creatures", &CREATURES)?,
        })
    }

    pub fn to_json(&self) -> Value {
        json!({
            "colors": {
                "saturation": self.colors.saturation,
                "contrast": self.colors.contrast,
                "background_lightness": self.colors.background_lightness,
                "text_lightness_max": self.colors.text_lightness_max,
            },
            "spacing": {
                "gaps_in": self.spacing.gaps_in,
                "gaps_out": self.spacing.gaps_out,
                "border_size": self.spacing.border_size,
            },
            "movement": self.movement,
            "tiles": self.tiles,
            "creatures": self.creatures,
        })
    }
}

/// The one JSON object in an agent's answer. Agents like to wrap it in a code fence or a sentence,
/// so the text from the first `{` to the last `}` is taken; anything else in it is a refusal.
pub fn from_answer(text: &str) -> Result<Mood, String> {
    let (start, end) = match (text.find('{'), text.rfind('}')) {
        (Some(s), Some(e)) if s < e => (s, e),
        _ => return Err("the agent's answer has no JSON object in it".into()),
    };
    let v: Value = serde_json::from_str(&text[start..=end]).map_err(|e| format!("the agent's answer is not one JSON object: {e}"))?;
    Mood::from_json(&v)
}

#[cfg(test)]
mod tests {
    use super::*;

    pub fn good() -> Value {
        json!({
            "colors": { "saturation": 0.3, "contrast": 0.5, "background_lightness": 0.16, "text_lightness_max": 0.86 },
            "spacing": { "gaps_in": 4, "gaps_out": 8, "border_size": 2 },
            "movement": "calm", "tiles": "keep", "creatures": "bold"
        })
    }

    #[test]
    fn a_full_list_in_range_is_taken_and_comes_back_the_same() {
        let m = Mood::from_json(&good()).unwrap();
        assert_eq!(m.spacing, Spacing { gaps_in: 4, gaps_out: 8, border_size: 2 });
        assert_eq!(Mood::from_json(&m.to_json()).unwrap(), m);
    }

    #[test]
    fn values_outside_their_range_are_refused_not_bent() {
        let cases = [
            ("/colors/background_lightness", json!(0.02), "outside 0.04..0.3"),
            ("/colors/background_lightness", json!(0.6), "outside"),
            ("/colors/saturation", json!(1.5), "outside"),
            ("/colors/text_lightness_max", json!("light"), "must be a number"),
            ("/spacing/gaps_out", json!(40), "outside 0..20"),
            ("/spacing/border_size", json!(0), "outside 1..4"),
            ("/spacing/gaps_in", json!(2.5), "whole number"),
            ("/spacing/gaps_in", json!(-1), "whole number"),
            ("/movement", json!("wild"), "must be one of still, calm, lively"),
            ("/tiles", json!("floating"), "must be one of keep, tiling, scrolling"),
            ("/creatures", json!(3), "must be one of"),
        ];
        for (ptr, val, want) in cases {
            let mut v = good();
            *v.pointer_mut(ptr).unwrap() = val;
            let e = Mood::from_json(&v).unwrap_err();
            assert!(e.contains(want), "{ptr}: {e}");
        }
    }

    #[test]
    fn unknown_or_missing_values_are_refused() {
        let mut v = good();
        v["colors"]["script"] = json!("rm -rf ~");
        assert!(Mood::from_json(&v).unwrap_err().contains("not on the list: \"script\""));
        let mut v = good();
        v["exec"] = json!("hyprctl dispatch exit");
        assert!(Mood::from_json(&v).unwrap_err().contains("not on the list"));
        let mut v = good();
        v["spacing"].as_object_mut().unwrap().remove("gaps_in");
        assert!(Mood::from_json(&v).unwrap_err().contains("spacing.gaps_in is missing"));
        assert!(Mood::from_json(&json!([1, 2])).is_err());
    }

    #[test]
    fn the_object_is_found_inside_a_fence_and_nothing_else_counts() {
        let fenced = format!("Here you go:\n```json\n{}\n```\n", good());
        assert_eq!(from_answer(&fenced).unwrap(), Mood::from_json(&good()).unwrap());
        assert!(from_answer("no").unwrap_err().contains("no JSON object"));
        assert!(from_answer(&format!("{} and also {}", good(), good())).is_err(), "two objects are not one");
    }
}
