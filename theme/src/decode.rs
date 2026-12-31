//! Image decoding off Windows, with the `image` crate in place of Windows Imaging Component
//! (`waifer_sys::image`, which the Windows build keeps using). Same output shape: straight
//! (not premultiplied) 8-bit RGBA, rows top to bottom, first frame only.

use std::path::Path;

/// A decoded image: `rgba` holds `width * height * 4` bytes.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RgbaImage {
    pub width: u32,
    pub height: u32,
    pub rgba: Vec<u8>,
}

/// Decodes the first frame of a PNG, JPEG, WebP, GIF or BMP file. The format comes from the
/// file's bytes, not its name.
pub fn decode_file(path: &Path) -> Result<RgbaImage, String> {
    let img = image::ImageReader::open(path)
        .and_then(|r| r.with_guessed_format())
        .map_err(|e| e.to_string())?
        .decode()
        .map_err(|e| e.to_string())?
        .to_rgba8();
    let (width, height) = img.dimensions();
    Ok(RgbaImage { width, height, rgba: img.into_raw() })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn decodes_a_png_to_straight_rgba() {
        let dir = std::env::temp_dir().join(format!("waifer-decode-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("two.png");
        let mut img = image::RgbaImage::new(2, 1);
        img.put_pixel(0, 0, image::Rgba([200, 30, 30, 255]));
        img.put_pixel(1, 0, image::Rgba([10, 20, 30, 128]));
        img.save(&path).unwrap();
        let got = decode_file(&path).unwrap();
        assert_eq!((got.width, got.height), (2, 1));
        assert_eq!(got.rgba, [200, 30, 30, 255, 10, 20, 30, 128]);
        assert!(decode_file(&dir.join("missing.png")).is_err());
        std::fs::remove_dir_all(&dir).unwrap();
    }
}
