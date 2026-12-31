//! Readability of dark themes made from many random colour sets: before and after
//! `readable::readable`. Each set is 1 to 8 random swatches with random weights, run through
//! every mode with random vibrance and contrast sliders. Before, some accents and terminal colours
//! are too faint on the background; after, every one must reach its floor.
//!
//! The pass rates print with `cargo test --manifest-path theme/Cargo.toml --test readability -- --nocapture`.

use eggentic_theme::color::{parse_hex, Rgb};
use eggentic_theme::contrast::ratio;
use eggentic_theme::extract::Swatch;
use eggentic_theme::modes::{theme_from_swatches_mode, Mode, Tuning};
use eggentic_theme::readable::{faint, readable, DIM_MIN, TEXT_ANSI, TEXT_MIN};

/// A small fixed-seed generator (xorshift64*), so every run checks the same sets.
struct Rng(u64);

impl Rng {
    fn next(&mut self) -> u64 {
        self.0 ^= self.0 >> 12;
        self.0 ^= self.0 << 25;
        self.0 ^= self.0 >> 27;
        self.0.wrapping_mul(0x2545_f491_4f6c_dd1d)
    }

    fn unit(&mut self) -> f64 {
        (self.next() >> 11) as f64 / (1u64 << 53) as f64
    }

    fn byte(&mut self) -> u8 {
        (self.next() >> 56) as u8
    }
}

fn swatches(rng: &mut Rng) -> Vec<Swatch> {
    let n = 1 + (rng.next() % 8) as usize;
    let raw: Vec<f64> = (0..n).map(|_| 0.05 + rng.unit()).collect();
    let total: f64 = raw.iter().sum();
    let mut sw: Vec<Swatch> =
        raw.iter().map(|w| Swatch { color: Rgb::new(rng.byte(), rng.byte(), rng.byte()), weight: w / total }).collect();
    sw.sort_by(|a, b| b.weight.total_cmp(&a.weight));
    sw
}

fn col(th: &serde_json::Value, p: &str) -> Rgb {
    parse_hex(th.pointer(p).unwrap().as_str().unwrap()).unwrap().0
}

#[derive(Default)]
struct Tally {
    sets: u32,
    faint_accent: u32,
    faint_ansi: u32,
    faint_color8: u32,
    faint_any: u32,
}

impl Tally {
    fn add(&mut self, th: &serde_json::Value) {
        let bg = col(th, "/semantic/bg_base");
        let accent = ratio(col(th, "/semantic/accent_primary"), bg) < TEXT_MIN;
        let ansi = TEXT_ANSI.iter().any(|i| ratio(col(th, &format!("/ansi/{i}")), bg) < TEXT_MIN);
        let c8 = ratio(col(th, "/ansi/8"), bg) < DIM_MIN;
        self.sets += 1;
        self.faint_accent += u32::from(accent);
        self.faint_ansi += u32::from(ansi);
        self.faint_color8 += u32::from(c8);
        self.faint_any += u32::from(!faint(th).unwrap().is_empty());
    }

    fn line(&self, label: &str) -> String {
        let pct = |n: u32| 100.0 * f64::from(n) / f64::from(self.sets);
        format!(
            "{label:<14} sets {:>6}  accent faint {:>5.1}%  a terminal colour faint {:>5.1}%  color8 faint {:>5.1}%  anything faint {:>5.1}%",
            self.sets,
            pct(self.faint_accent),
            pct(self.faint_ansi),
            pct(self.faint_color8),
            pct(self.faint_any)
        )
    }
}

#[test]
fn every_random_colour_set_reads_well_after_the_readability_pass() {
    const SETS_PER_MODE: u32 = 10_000;
    let mut rng = Rng(0x5eed_e66e_0001);
    let (mut before_all, mut after_all, mut before_neutral) = (Tally::default(), Tally::default(), Tally::default());
    let mut lines = Vec::new();
    let mut worst_after = f64::INFINITY;
    for mode in Mode::ALL {
        let (mut before, mut after) = (Tally::default(), Tally::default());
        for i in 0..SETS_PER_MODE {
            let sw = swatches(&mut rng);
            // A quarter of the sets keep the sliders neutral, the rest move them at random.
            let neutral = i % 4 == 0;
            let t = if neutral {
                Tuning::default()
            } else {
                Tuning { dark: true, vibrance: rng.unit() * 2.0 - 1.0, contrast: rng.unit() * 2.0 - 1.0 }
            };
            let raw = theme_from_swatches_mode(&sw, mode, t).unwrap();
            let fixed = readable(&raw).unwrap();
            for tally in [&mut before, &mut before_all] {
                tally.add(&raw);
            }
            if neutral {
                before_neutral.add(&raw);
            }
            for tally in [&mut after, &mut after_all] {
                tally.add(&fixed);
            }
            let bg = col(&fixed, "/semantic/bg_base");
            for p in ["/semantic/fg_primary", "/semantic/accent_primary", "/semantic/accent_secondary"]
                .into_iter()
                .map(String::from)
                .chain(TEXT_ANSI.iter().map(|i| format!("/ansi/{i}")))
            {
                worst_after = worst_after.min(ratio(col(&fixed, &p), bg));
            }
            assert_eq!(fixed["semantic"]["bg_base"], raw["semantic"]["bg_base"], "the background is never changed");
        }
        lines.push(format!("{}\n{}", before.line(&format!("{} before", mode.name())), after.line(&format!("{} after", mode.name()))));
    }
    println!("readability over {} random colour sets (floors: text {TEXT_MIN}:1, color8 {DIM_MIN}:1)", before_all.sets);
    println!("{}", before_neutral.line("neutral before"));
    for l in &lines {
        println!("{l}");
    }
    println!("{}", before_all.line("ALL before"));
    println!("{}", after_all.line("ALL after"));
    println!("lowest text contrast after: {worst_after:.2}:1");
    assert_eq!(after_all.faint_any, 0, "every colour reads well after the pass");
    assert!(worst_after >= TEXT_MIN);
    assert!(before_all.faint_any > 0, "the random sets do reach the faint cases the pass is for");
}
