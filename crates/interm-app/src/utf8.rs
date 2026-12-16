//! Turns PTY byte chunks into text without breaking characters split across two reads.

/// Carries an incomplete trailing UTF-8 sequence from one chunk to the next.
#[derive(Debug, Default)]
pub struct Utf8Carry {
    pending: Vec<u8>,
}

impl Utf8Carry {
    /// Returns all complete text so far. An incomplete trailing sequence (at most 3 bytes) is kept
    /// for the next call; invalid bytes become U+FFFD.
    pub fn push(&mut self, bytes: &[u8]) -> String {
        self.pending.extend_from_slice(bytes);
        let mut out = String::with_capacity(self.pending.len());
        let mut rest: &[u8] = &self.pending;
        loop {
            match std::str::from_utf8(rest) {
                Ok(s) => {
                    out.push_str(s);
                    rest = &[];
                    break;
                }
                Err(e) => {
                    let (good, bad) = rest.split_at(e.valid_up_to());
                    // `good` was just validated by from_utf8, so this cannot fail.
                    out.push_str(std::str::from_utf8(good).unwrap_or_default());
                    match e.error_len() {
                        Some(n) => {
                            out.push('\u{fffd}');
                            rest = &bad[n..];
                        }
                        None => {
                            rest = bad; // incomplete sequence at the end: wait for more bytes
                            break;
                        }
                    }
                }
            }
        }
        self.pending = rest.to_vec();
        out
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn utf8_carry_reassembles_split_codepoint() {
        let glyph = "❯".as_bytes();
        let mut c = Utf8Carry::default();
        assert_eq!(c.push(&glyph[..2]), "");
        assert_eq!(c.push(&glyph[2..]), "❯");
    }

    #[test]
    fn utf8_carry_passes_ascii_through() {
        let mut c = Utf8Carry::default();
        assert_eq!(c.push(b"hello\r\n"), "hello\r\n");
    }

    #[test]
    fn utf8_carry_replaces_invalid_byte() {
        let mut c = Utf8Carry::default();
        assert_eq!(c.push(&[0xff, b'a']), "\u{fffd}a");
    }

    #[test]
    fn utf8_carry_keeps_text_before_a_split_tail() {
        let mut bytes = b"ok ".to_vec();
        bytes.extend_from_slice(&"é".as_bytes()[..1]);
        let mut c = Utf8Carry::default();
        assert_eq!(c.push(&bytes), "ok ");
        assert_eq!(c.push(&"é".as_bytes()[1..]), "é");
    }
}
