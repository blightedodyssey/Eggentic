//! Go quotes a number it cannot store in an int as written (`number 1e0`), but serde_json keeps
//! only the parsed value. This finds the text of the number at an object path in the original
//! JSON, for that one message. Keys match as Go's decoder matches them: exactly, else ignoring
//! ASCII case, the first match in document order.

/// The literal text of the number at `path` (object keys only) in `json`, if there is one.
pub fn number_at(json: &str, path: &[&str]) -> Option<String> {
    let mut sc = Scanner { b: json.as_bytes(), i: 0 };
    let mut level = 0;
    loop {
        sc.ws();
        if level == path.len() {
            return sc.number();
        }
        let start = sc.i;
        // Exact match first, then case-insensitive, both in document order.
        let found = sc.find_key(path[level], true).or_else(|| {
            sc.i = start;
            sc.find_key(path[level], false)
        });
        found?;
        level += 1;
    }
}

struct Scanner<'a> {
    b: &'a [u8],
    i: usize,
}

impl Scanner<'_> {
    fn ws(&mut self) {
        while self.b.get(self.i).is_some_and(|c| c.is_ascii_whitespace()) {
            self.i += 1;
        }
    }

    fn eat(&mut self, c: u8) -> Option<()> {
        self.ws();
        (self.b.get(self.i) == Some(&c)).then(|| self.i += 1)
    }

    /// A string's raw contents (escapes undone only for plain ASCII escapes, enough for keys).
    fn string(&mut self) -> Option<String> {
        self.eat(b'"')?;
        let mut out = Vec::new();
        while let Some(&c) = self.b.get(self.i) {
            self.i += 1;
            match c {
                b'"' => return String::from_utf8(out).ok(),
                b'\\' => {
                    let e = *self.b.get(self.i)?;
                    self.i += 1;
                    match e {
                        b'u' => {
                            let hex = std::str::from_utf8(self.b.get(self.i..self.i + 4)?).ok()?;
                            self.i += 4;
                            let ch = char::from_u32(u32::from_str_radix(hex, 16).ok()?).unwrap_or('\u{fffd}');
                            out.extend_from_slice(ch.to_string().as_bytes());
                        }
                        b'n' => out.push(b'\n'),
                        b't' => out.push(b'\t'),
                        b'r' => out.push(b'\r'),
                        b'b' => out.push(8),
                        b'f' => out.push(12),
                        other => out.push(other),
                    }
                }
                _ => out.push(c),
            }
        }
        None
    }

    fn number(&mut self) -> Option<String> {
        self.ws();
        let start = self.i;
        while self.b.get(self.i).is_some_and(|c| matches!(c, b'-' | b'+' | b'.' | b'e' | b'E' | b'0'..=b'9')) {
            self.i += 1;
        }
        (self.i > start).then(|| String::from_utf8_lossy(&self.b[start..self.i]).into_owned())
    }

    /// Skips one value of any kind.
    fn skip(&mut self) -> Option<()> {
        self.ws();
        match *self.b.get(self.i)? {
            b'"' => self.string().map(drop),
            b'{' | b'[' => {
                let mut depth = 0usize;
                while let Some(&c) = self.b.get(self.i) {
                    match c {
                        b'"' => {
                            self.string()?;
                            continue;
                        }
                        b'{' | b'[' => depth += 1,
                        b'}' | b']' => {
                            depth -= 1;
                            if depth == 0 {
                                self.i += 1;
                                return Some(());
                            }
                        }
                        _ => {}
                    }
                    self.i += 1;
                }
                None
            }
            _ => {
                while self.b.get(self.i).is_some_and(|c| !matches!(c, b',' | b'}' | b']')) {
                    self.i += 1;
                }
                Some(())
            }
        }
    }

    /// Moves to the value of `key` in the object that starts here.
    fn find_key(&mut self, key: &str, exact: bool) -> Option<()> {
        self.eat(b'{')?;
        loop {
            let k = self.string()?;
            self.eat(b':')?;
            if (exact && k == key) || (!exact && k.eq_ignore_ascii_case(key)) {
                return Some(());
            }
            self.skip()?;
            self.eat(b',')?;
        }
    }
}

#[cfg(test)]
mod tests {
    use super::number_at;

    #[test]
    fn finds_number_text_by_path() {
        let j = r#"{"a": "x{\"", "Theme": {"geometry": [1, {"b": 2}], "GEOMETRY": {"bar_height": 3.50e1}}, "version": 1e0}"#;
        assert_eq!(number_at(j, &["version"]).as_deref(), Some("1e0"));
        assert_eq!(number_at(j, &["theme", "geometry", "bar_height"]), None, "first match is the array");
        assert_eq!(number_at(r#"{"Theme": {"Geometry": {"bar_height": 3.50e1}}}"#, &["theme", "geometry", "bar_height"]).as_deref(), Some("3.50e1"));
        assert_eq!(number_at(r#"{"version": "1"}"#, &["version"]), None);
        assert_eq!(number_at(r#"{"x": 1}"#, &["version"]), None);
    }
}
