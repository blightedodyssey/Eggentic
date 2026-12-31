//! Colour maths ported from `waifer-shell/compiler/color.go`: hex parse and print, HSL, mix,
//! WCAG relative luminance and hue distance. Results that go through `to8` match Go exactly;
//! luminance uses `powf`, which may differ from Go's `math.Pow` in the last bit.

/// The largest value an 8-bit channel holds.
pub const CHANNEL_MAX: f32 = 255.0;

/// An sRGB colour with 8-bit channels.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Rgb {
    pub r: u8,
    pub g: u8,
    pub b: u8,
}

/// Reads `#rrggbb` or `#rrggbbaa` (the `#` optional, surrounding whitespace ignored); alpha is 255
/// when absent. Only hex digits are accepted, as Go's `strconv.ParseUint(h, 16, 32)` does.
pub fn parse_hex(s: &str) -> Result<(Rgb, u8), String> {
    let t = s.trim();
    let h = t.strip_prefix('#').unwrap_or(t);
    if (h.len() != 6 && h.len() != 8) || !h.bytes().all(|b| b.is_ascii_hexdigit()) {
        return Err(format!("bad colour {s:?}"));
    }
    let v = u32::from_str_radix(h, 16).map_err(|_| format!("bad colour {s:?}"))?;
    Ok(if h.len() == 6 {
        (Rgb { r: (v >> 16) as u8, g: (v >> 8) as u8, b: v as u8 }, 255)
    } else {
        (Rgb { r: (v >> 24) as u8, g: (v >> 16) as u8, b: (v >> 8) as u8 }, v as u8)
    })
}

impl Rgb {
    pub const fn new(r: u8, g: u8, b: u8) -> Self {
        Self { r, g, b }
    }

    /// `#rrggbb`, lower-case.
    pub fn hex(self) -> String {
        format!("#{:02x}{:02x}{:02x}", self.r, self.g, self.b)
    }

    /// Hue 0..360, saturation and lightness 0..1.
    pub fn hsl(self) -> (f64, f64, f64) {
        let (r, g, b) = (f64::from(self.r) / 255.0, f64::from(self.g) / 255.0, f64::from(self.b) / 255.0);
        let (mx, mn) = (r.max(g.max(b)), r.min(g.min(b)));
        let l = (mx + mn) / 2.0;
        let d = mx - mn;
        if d == 0.0 {
            return (0.0, 0.0, l);
        }
        let s = if l > 0.5 { d / (2.0 - mx - mn) } else { d / (mx + mn) };
        let h = if mx == r {
            (g - b) / d + if g < b { 6.0 } else { 0.0 }
        } else if mx == g {
            (b - r) / d + 2.0
        } else {
            (r - g) / d + 4.0
        };
        (h * 60.0, s, l)
    }
}

/// `#rrggbbaa` for alpha in 0..1 (clamped).
pub fn with_alpha(c: Rgb, a: f64) -> String {
    format!("{}{:02x}", c.hex(), to8(a))
}

// Not `clamp`: this turns NaN into 1.0, while `clamp` passes it through and `to8` would give 0.
#[allow(clippy::manual_clamp)]
fn clamp01(v: f64) -> f64 {
    v.min(1.0).max(0.0)
}

/// 0..1 to 0..255, clamped, rounding half away from zero like Go's `math.Round`.
fn to8(v: f64) -> u8 {
    (clamp01(v) * 255.0).round() as u8
}

/// The colour for hue (any degrees, wrapped), saturation and lightness (clamped to 0..1).
pub fn from_hsl(h: f64, s: f64, l: f64) -> Rgb {
    let mut h = h % 360.0; // Rust's % keeps the dividend's sign, like Go's math.Mod
    if h < 0.0 {
        h += 360.0;
    }
    let (s, l) = (clamp01(s), clamp01(l));
    let c = (1.0 - (2.0 * l - 1.0).abs()) * s;
    let x = c * (1.0 - ((h / 60.0) % 2.0 - 1.0).abs());
    let m = l - c / 2.0;
    let (r, g, b) = match h {
        h if h < 60.0 => (c, x, 0.0),
        h if h < 120.0 => (x, c, 0.0),
        h if h < 180.0 => (0.0, c, x),
        h if h < 240.0 => (0.0, x, c),
        h if h < 300.0 => (x, 0.0, c),
        _ => (c, 0.0, x),
    };
    Rgb::new(to8(r + m), to8(g + m), to8(b + m))
}

/// Blends `a` toward `b` by `t` (0 = a, 1 = b; clamped).
pub fn mix(a: Rgb, b: Rgb, t: f64) -> Rgb {
    let t = clamp01(t);
    let f = |x: u8, y: u8| to8((f64::from(x) * (1.0 - t) + f64::from(y) * t) / 255.0);
    Rgb::new(f(a.r, b.r), f(a.g, b.g), f(a.b, b.b))
}

/// WCAG relative luminance, 0..1.
pub fn luminance(c: Rgb) -> f64 {
    let lin = |v: u8| {
        let x = f64::from(v) / 255.0;
        if x <= 0.03928 { x / 12.92 } else { ((x + 0.055) / 1.055).powf(2.4) }
    };
    0.2126 * lin(c.r) + 0.7152 * lin(c.g) + 0.0722 * lin(c.b)
}

/// The signed shortest hue difference `b - a`, in -180..180.
pub fn hue_delta(a: f64, b: f64) -> f64 {
    ((b - a + 540.0) % 360.0 + 360.0) % 360.0 - 180.0
}

#[cfg(test)]
mod tests {
    use super::*;

    // Ported from Go's TestHexAndHSLRoundTrip.
    #[test]
    fn hex_and_hsl_round_trip() {
        let (c, a) = parse_hex("#3a7bd5cc").unwrap();
        assert_eq!((c.hex().as_str(), a), ("#3a7bd5", 0xcc));
        for c in [Rgb::new(200, 30, 30), Rgb::new(30, 200, 90), Rgb::new(10, 10, 10), Rgb::new(250, 250, 250), Rgb::new(120, 120, 130)] {
            let (h, s, l) = c.hsl();
            let o = from_hsl(h, s, l);
            let near = |x: u8, y: u8| (i16::from(x) - i16::from(y)).abs() <= 1;
            assert!(near(c.r, o.r) && near(c.g, o.g) && near(c.b, o.b), "round trip {c:?} -> {o:?}");
        }
        assert!(parse_hex("blue").is_err());
    }

    // Expected values printed by Go's color.go (%.17g for floats).
    #[test]
    fn matches_go_values() {
        let hsl = [
            ((200, 30, 30), (0.0, 0.739_130_434_782_608_6, 0.45098039215686275), 0.13301644130157075),
            ((30, 200, 90), (141.1764705882353, 0.739_130_434_782_608_6, 0.45098039215686275), 0.42322757680019285),
            ((10, 10, 10), (0.0, 0.0, 0.039_215_686_274_509_8), 0.003_035_269_835_488_375),
            ((250, 250, 250), (0.0, 0.0, 0.980_392_156_862_745_1), 0.9559733532492859),
            ((120, 120, 130), (240.0, 0.039_999_999_999_999_97, 0.49019607843137253), 0.19037717105884247),
            ((58, 123, 213), (214.83870967741936, 0.648_535_564_853_556_7, 0.531_372_549_019_607_8), 0.19869554618323965),
        ];
        for ((r, g, b), want, lum) in hsl {
            let c = Rgb::new(r, g, b);
            assert_eq!(c.hsl(), want, "hsl of {c:?}");
            assert!((luminance(c) - lum).abs() < 1e-15, "luminance of {c:?}");
        }
        let from = [
            ((0.0, 1.0, 0.5), "#ff0000"), ((359.9, 0.5, 0.5), "#bf4040"), ((-30.0, 0.8, 0.3), "#8a0f4d"),
            ((725.0, 0.2, 0.9), "#ebe1e0"), ((180.0, 1.5, -0.1), "#000000"), ((120.5, 0.33, 0.61), "#7bbc7b"),
        ];
        for ((h, s, l), want) in from {
            assert_eq!(from_hsl(h, s, l).hex(), want, "from_hsl({h}, {s}, {l})");
        }
        assert_eq!(mix(Rgb::new(255, 0, 0), Rgb::new(0, 0, 255), 0.5).hex(), "#800080");
        assert_eq!(mix(Rgb::new(10, 20, 30), Rgb::new(200, 100, 50), 0.15).hex(), "#272021");
        assert_eq!(mix(Rgb::new(1, 2, 3), Rgb::new(4, 5, 6), 2.0).hex(), "#040506");
        assert_eq!(with_alpha(Rgb::new(1, 2, 3), 0.72), "#010203b8");
        assert_eq!(with_alpha(Rgb::new(1, 2, 3), 1.5), "#010203ff");
        assert_eq!((hue_delta(350.0, 10.0), hue_delta(10.0, 350.0), hue_delta(0.0, 180.0)), (20.0, -20.0, -180.0));
    }

    #[test]
    fn reads_both_lengths_and_refuses_the_rest() {
        assert_eq!(parse_hex("#0b0b0db8"), Ok((Rgb { r: 11, g: 11, b: 13 }, 184)));
        assert_eq!(parse_hex(" ffffff "), Ok((Rgb { r: 255, g: 255, b: 255 }, 255)));
        for bad in ["#fff", "#+fffff", "#gggggg", "##ffffff", ""] {
            assert!(parse_hex(bad).is_err(), "{bad} should fail");
        }
    }
}
