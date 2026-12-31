//! Dominant colours of an image, ported from `waifer-shell/compiler/extract.go`: a grid sample
//! of about 4096 pixels, farthest-point seeding, then 12 Lloyd iterations of k-means. Every
//! step, including the float summation order, follows Go, so the swatches match exactly.

use crate::color::Rgb;

/// One dominant colour and the share of sampled pixels it covers.
#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Swatch {
    pub color: Rgb,
    pub weight: f64,
}

type Px = [f64; 3];

/// Up to `k` dominant colours of a straight-alpha RGBA image, heaviest first. Empty when the
/// image has no pixel at least half opaque.
pub fn extract_swatches(width: u32, height: u32, rgba: &[u8], k: usize) -> Vec<Swatch> {
    let k = k.max(1);
    let samples = sample_pixels(width, height, rgba, 4096);
    if samples.is_empty() {
        return Vec::new();
    }
    let mut cents = seed_centroids(&samples, k);
    let mut assign = vec![0usize; samples.len()];
    for _ in 0..12 {
        let mut sums = vec![[0.0f64; 3]; cents.len()];
        let mut counts = vec![0usize; cents.len()];
        for (i, p) in samples.iter().enumerate() {
            let best = nearest(p, &cents);
            assign[i] = best;
            for c in 0..3 {
                sums[best][c] += p[c];
            }
            counts[best] += 1;
        }
        for j in 0..cents.len() {
            if counts[j] > 0 {
                for c in 0..3 {
                    cents[j][c] = sums[j][c] / counts[j] as f64;
                }
            }
        }
    }
    let mut counts = vec![0usize; cents.len()];
    for &a in &assign {
        counts[a] += 1;
    }
    let mut out: Vec<Swatch> = cents
        .iter()
        .zip(&counts)
        .filter(|(_, &n)| n > 0)
        .map(|(c, &n)| Swatch {
            color: Rgb::new(c[0].round() as u8, c[1].round() as u8, c[2].round() as u8),
            weight: n as f64 / samples.len() as f64,
        })
        .collect();
    out.sort_by(|a, b| b.weight.total_cmp(&a.weight)); // stable, like Go's sort.SliceStable
    out
}

/// Every `step`-th pixel in both directions, where `step` spreads about `target` samples over
/// the image. Like Go's `img.At(x, y).RGBA()`, colours are premultiplied by alpha in 16 bits and
/// cut back to 8, and pixels under half alpha are skipped.
fn sample_pixels(width: u32, height: u32, rgba: &[u8], target: usize) -> Vec<Px> {
    let (w, h) = (width as usize, height as usize);
    if w == 0 || h == 0 || rgba.len() < w * h * 4 {
        return Vec::new();
    }
    let step = (((w * h) as f64 / target as f64).sqrt().max(1.0)) as usize;
    let mut out = Vec::new();
    for y in (0..h).step_by(step) {
        for x in (0..w).step_by(step) {
            let p = &rgba[(y * w + x) * 4..][..4];
            let a = u32::from(p[3]) * 0x101;
            if a < 0x8000 {
                continue;
            }
            let ch = |v: u8| f64::from((u32::from(v) * 0x101 * a / 0xffff) >> 8);
            out.push([ch(p[0]), ch(p[1]), ch(p[2])]);
        }
    }
    out
}

fn dist2(a: &Px, b: &Px) -> f64 {
    let (dr, dg, db) = (a[0] - b[0], a[1] - b[1], a[2] - b[2]);
    dr * dr + dg * dg + db * db
}

fn nearest(p: &Px, cents: &[Px]) -> usize {
    let (mut best, mut bd) = (0, f64::MAX);
    for (i, c) in cents.iter().enumerate() {
        let d = dist2(p, c);
        if d < bd {
            (best, bd) = (i, d);
        }
    }
    best
}

/// The sample nearest the mean, then repeatedly the sample farthest from every chosen centroid.
fn seed_centroids(samples: &[Px], k: usize) -> Vec<Px> {
    let mut mean = [0.0f64; 3];
    for p in samples {
        for c in 0..3 {
            mean[c] += p[c];
        }
    }
    for m in &mut mean {
        *m /= samples.len() as f64;
    }
    let first = nearest(&mean, samples);
    let mut cents = vec![samples[first]];
    let mut min_d: Vec<f64> = samples.iter().map(|p| dist2(p, &cents[0])).collect();
    while cents.len() < k {
        let (mut far, mut fd) = (None, 0.0);
        for (i, &d) in min_d.iter().enumerate() {
            if d > fd {
                (far, fd) = (Some(i), d);
            }
        }
        let Some(far) = far else { break }; // every remaining sample duplicates a centroid
        cents.push(samples[far]);
        for (i, p) in samples.iter().enumerate() {
            let d = dist2(p, &samples[far]);
            if d < min_d[i] {
                min_d[i] = d;
            }
        }
    }
    cents
}

#[cfg(test)]
mod tests {
    use super::*;

    fn image(w: u32, h: u32, f: impl Fn(u32, u32) -> [u8; 4]) -> Vec<u8> {
        let mut out = Vec::new();
        for y in 0..h {
            for x in 0..w {
                out.extend_from_slice(&f(x, y));
            }
        }
        out
    }

    // Like Go's TestExtractSwatchesFindsTwoHalves and ...SolidImageGivesOneSwatch.
    #[test]
    fn finds_two_halves_and_one_swatch_for_a_solid_image() {
        let px = image(100, 50, |x, _| if x < 60 { [200, 30, 30, 255] } else { [30, 30, 200, 255] });
        let sw = extract_swatches(100, 50, &px, 4);
        assert_eq!(sw.len(), 2);
        assert_eq!((sw[0].color, sw[1].color), (Rgb::new(200, 30, 30), Rgb::new(30, 30, 200)));
        assert!((sw[0].weight - 0.6).abs() < 0.05, "{}", sw[0].weight);
        let solid = image(10, 10, |_, _| [9, 8, 7, 255]);
        assert_eq!(extract_swatches(10, 10, &solid, 8), [Swatch { color: Rgb::new(9, 8, 7), weight: 1.0 }]);
        assert!(extract_swatches(4, 4, &image(4, 4, |_, _| [1, 2, 3, 127]), 8).is_empty(), "under half alpha");
    }
}
