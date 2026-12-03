# FR-6 attention fixtures (S10, DEV-008)

Raw pill output recorded in InTerm with `scripts/dev.ps1 capture` (`INTERM_CAPTURE_DIR`, see
`internal/manager/capture.go`) on the bundled Microsoft ConPTY, 2026-12-03. Replayed on virtual time by
`fixtures_test.go`.

Record format, one JSON object per line (`t` = ms since the pill started):
`{"t","d"}` output chunk · `{"t","resize":[cols,rows]}` · `{"t","in"}` bytes InTerm wrote back (OSC 7501
reply) · `{"t","key":n}` n bytes of user input were sent (content never recorded).

| Fixture | Session | Expected |
| :--- | :--- | :--- |
| `claude-session-question.jsonl` | Claude Code 2.1.334: git commands, then an AskUserQuestion picker | one `blocked kind=question` attention period, then clear |
| `claude-question.jsonl` | Claude Code: a single picker question | one attention period, then clear |
| `agy-question-auth-blip.jsonl` | Antigravity CLI 1.5.23: startup `blocked kind=auth` for ~0.4 s, then a question | the auth blip is ignored; one question period |
| `log-*.jsonl` | `npm run dev` (Vite), `go test` pass and setup failure, `dir`, `git pull`, `git log` pager, `node` REPL | never any attention |

**Scrubbed:** email addresses → `dev@example.com`; the account username → `developer`; the Windows user
folder → `user`; a commit author's real name → `Dev Example User`. Nothing else was changed, except:

**Reconstructed:** `log-git-log-pager.jsonl` was recorded before key recording existed. The 7 records marked
`"reconstructed":true` add a 1-byte key 50 ms before each terminal bell: in `less` a bell only follows a
keypress (scrolling past the end). Replace with a fresh recording to drop them.
