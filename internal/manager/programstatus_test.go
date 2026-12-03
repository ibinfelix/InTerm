package manager

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
)

func scanAll(chunks ...string) termSignals {
	var s termSignalScanner
	var all termSignals
	for _, c := range chunks {
		got := s.scan([]byte(c))
		all.Queries += got.Queries
		all.Reports = append(all.Reports, got.Reports...)
		all.Notify = append(all.Notify, got.Notify...)
	}
	return all
}

func b64(s string) string { return base64.RawStdEncoding.EncodeToString([]byte(s)) }

func TestTermSignalScannerQueries(t *testing.T) {
	cases := []struct {
		name   string
		chunks []string
		want   int
	}{
		{"bel terminated (Claude Code / agy capture)", []string{"\x1b]7501;?\x07"}, 1},
		{"st terminated", []string{"\x1b]7501;?\x1b\\"}, 1},
		{"Claude's real startup chunk", []string{"\x1b]0;✳ Claude Code\x07\x1b[>0q\x1b[?u\x1b]7501;?\x07"}, 1},
		{"followed by other sequences (agy)", []string{"\x1b]7501;?\x07\x1b[>4m\x1b[?1049h"}, 1},
		{"two queries", []string{"a\x1b]7501;?\x07b\x1b]7501;?\x1b\\c"}, 2},
		{"split inside prefix", []string{"xx\x1b]75", "01;?\x07"}, 1},
		{"split before terminator", []string{"\x1b]7501;?", "\x07"}, 1},
		{"split inside ST", []string{"\x1b]7501;?\x1b", "\\"}, 1},
		{"split after ESC only", []string{"text\x1b", "]7501;?\x07"}, 1},
		{"query with extra pairs is the terminal's reply, not a query", []string{"\x1b]7501;?:states=idle\x07"}, 0},
		{"other OSC", []string{"\x1b]0;?\x07\x1b]9;hi\x07"}, 0},
		{"plain text", []string{"7501;?", "hello"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scanAll(tc.chunks...).Queries; got != tc.want {
				t.Fatalf("got %d queries, want %d", got, tc.want)
			}
		})
	}
}

func TestTermSignalScannerSplitAtEveryByte(t *testing.T) {
	seq := "pre\x1b]0;title\x07mid\x1b]7501;state=blocked:kind=permission:app=claude-code:msg=" + b64("Run git status?") + "\x1b\\post\x07"
	want := scanAll(seq)
	if len(want.Reports) != 1 || len(want.Notify) != 1 {
		t.Fatalf("baseline: %+v", want)
	}
	for i := 1; i < len(seq); i++ {
		if got := scanAll(seq[:i], seq[i:]); !reflect.DeepEqual(got, want) {
			t.Fatalf("split at %d: got %+v, want %+v", i, got, want)
		}
	}
}

func TestTermSignalScannerReports(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []statusReport
	}{
		{"claude idle (probe test)", "\x1b]7501;state=idle:app=claude-code\x07",
			[]statusReport{{State: "idle", App: "claude-code"}}},
		{"agy idle (probe test)", "\x1b]7501;state=idle:app=antigravity\x1b\\",
			[]statusReport{{State: "idle", App: "antigravity"}}},
		{"blocked with base64 msg and padding", "\x1b]7501;state=blocked:kind=question:msg=" + base64.StdEncoding.EncodeToString([]byte("Pick one")) + "\x07",
			[]statusReport{{State: "blocked", Kind: "question", Msg: "Pick one"}}},
		{"whitespace, unknown keys, malformed pairs, last wins", "\x1b]7501; state = working : future=1 : junk : state=blocked : kind=permission\x07",
			[]statusReport{{State: "blocked", Kind: "permission"}}},
		{"kind dropped unless blocked", "\x1b]7501;state=working:kind=permission\x07",
			[]statusReport{{State: "working"}}},
		{"unknown kind treated as absent", "\x1b]7501;state=blocked:kind=coffee\x07",
			[]statusReport{{State: "blocked"}}},
		{"child record keeps its id", "\x1b]7501;state=working:id=bash/1\x07",
			[]statusReport{{State: "working", ID: "bash/1"}}},
		{"clear", "\x1b]7501;state=clear\x07", []statusReport{{State: "clear"}}},
		{"missing state is ignored", "\x1b]7501;app=x\x07", nil},
		{"unknown state is ignored", "\x1b]7501;state=sleeping\x07", nil},
		{"bad base64 discards the report", "\x1b]7501;state=blocked:msg=***\x07", nil},
		{"control character in msg discards the report", "\x1b]7501;state=blocked:msg=" + b64("a\nb") + "\x07", nil},
		{"oversized sequence is discarded", "\x1b]7501;state=blocked:msg=" + strings.Repeat("A", 5000) + "\x07", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := scanAll(tc.in)
			if !reflect.DeepEqual(got.Reports, tc.want) {
				t.Fatalf("got %+v, want %+v", got.Reports, tc.want)
			}
			if len(got.Notify) != 0 {
				t.Fatalf("OSC 7501 must not count as a notification: %v", got.Notify)
			}
		})
	}
}

func TestTermSignalScannerNotifications(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"standalone BEL", "Done\x07", []string{"bell"}},
		{"title BEL terminators are not bells", "\x1b]0;✳ Claude Code\x07\x1b]2;x\x07", nil},
		{"OSC 9 notification", "\x1b]9;Claude needs your permission\x07", []string{"Claude needs your permission"}},
		{"OSC 9;4 is ConEmu progress, not a notification", "\x1b]9;4;1;50\x07", nil},
		{"OSC 777 notify", "\x1b]777;notify;Claude Code;Waiting for input\x1b\\", []string{"Claude Code;Waiting for input"}},
		{"InTerm's own start sentinel is not a notification", "\x1b]777;INTERM_START\x07", nil},
		{"CSI sequences are ignored", "\x1b[2J\x1b[?25l\x1b[31mred\x1b[0m", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scanAll(tc.in).Notify; !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOSC7501ReplyIsSpecConformant(t *testing.T) {
	// Rev 0.4: a supporting terminal MUST reply with "?" (optionally ":states=...:kinds=..."), ST-terminated.
	r := string(osc7501Reply)
	if !strings.HasPrefix(r, "\x1b]7501;?") || !strings.HasSuffix(r, "\x1b\\") {
		t.Fatalf("malformed reply %q", r)
	}
	// and InTerm's own scanner must not mistake its reply for a query or a report
	if got := scanAll(r); got.Queries != 0 || len(got.Reports) != 0 {
		t.Fatalf("reply re-detected: %+v", got)
	}
}

func TestPillEnvAddsAgentStatusOptIn(t *testing.T) {
	env := pillEnv([]string{"PATH=C:/x", "Foo=bar"})
	if env[len(env)-1] != "AGY_CLI_OSC7501=on" || len(env) != 3 {
		t.Fatalf("expected AGY_CLI_OSC7501=on appended, got %v", env)
	}
	// the user's own value wins (case-insensitive, like Windows)
	env = pillEnv([]string{"agy_cli_osc7501=off"})
	if len(env) != 1 || env[0] != "agy_cli_osc7501=off" {
		t.Fatalf("user opt-out must be preserved, got %v", env)
	}
}
