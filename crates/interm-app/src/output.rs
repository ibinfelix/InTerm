//! Per-command output filter: drops shell start-up noise before the start sentinel, then yields text.

use crate::utf8::Utf8Carry;

/// Bytes buffered while waiting for the sentinel before giving up (same as v1.1 `handleChunk`).
const PRE_START_LIMIT: usize = 4096;

/// Feeds PTY chunks of one command and returns the text to show in the main pane.
#[derive(Debug, Default)]
pub struct CommandOutput {
    seen_start: bool,
    pre_start: Vec<u8>,
    text: Utf8Carry,
}

impl CommandOutput {
    pub fn push(&mut self, chunk: &[u8]) -> String {
        if self.seen_start {
            return self.text.push(chunk);
        }
        self.pre_start.extend_from_slice(chunk);
        let sentinel = interm_pty::START_SENTINEL.as_bytes();
        let start = match self
            .pre_start
            .windows(sentinel.len())
            .position(|w| w == sentinel)
        {
            Some(at) => at + sentinel.len(),
            // v1.1 safety valve: a session that never prints the sentinel still shows its output.
            None if self.pre_start.len() > PRE_START_LIMIT => 0,
            None => return String::new(),
        };
        self.seen_start = true;
        let rest = std::mem::take(&mut self.pre_start).split_off(start);
        self.text.push(&rest)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use interm_pty::START_SENTINEL;

    #[test]
    fn drops_everything_before_the_sentinel() {
        let mut o = CommandOutput::default();
        assert_eq!(o.push(b"\x1b[2J\x1b]0;title\x07"), "");
        let mut chunk = START_SENTINEL.as_bytes().to_vec();
        chunk.extend_from_slice(b"hi\r\n");
        assert_eq!(o.push(&chunk), "hi\r\n");
        assert_eq!(o.push(b"more"), "more");
    }

    #[test]
    fn finds_a_sentinel_split_across_chunks() {
        let s = START_SENTINEL.as_bytes();
        let mut o = CommandOutput::default();
        assert_eq!(o.push(&s[..5]), "");
        let mut rest = s[5..].to_vec();
        rest.extend_from_slice("❯ ok".as_bytes());
        assert_eq!(o.push(&rest), "❯ ok");
    }

    #[test]
    fn passes_output_through_if_no_sentinel_arrives() {
        // Safety valve like v1.1: a program that never prints the sentinel still shows output.
        let mut o = CommandOutput::default();
        let big = vec![b'x'; 4097];
        assert_eq!(o.push(&big).len(), 4097);
    }
}
