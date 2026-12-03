package manager

import (
	"encoding/base64"
	"os"
	"strings"
)

// Terminal attention signals in a pill's raw output (S10, BL-005, FR-6, DEV-008):
//
//   - OSC 7501 Program Status Protocol (rev 0.4): "ESC ] 7501 ; key=value:key=value ST". Agent CLIs (Claude
//     Code >= 2.1.295, Antigravity CLI >= 1.4.0) report working/blocked/idle/done/error. They first send the
//     feature-detection query "ESC ] 7501 ; ?" and only report if the terminal answers (osc7501Reply).
//   - Generic notifications for tools without OSC 7501: a standalone BEL (not an OSC terminator),
//     OSC 9 (iTerm2/ConEmu notification; "9;4;" is ConEmu progress and is ignored) and OSC 777;notify.

// osc7501Reply answers the feature-detection query. It also lists the states/kinds InTerm understands
// (the spec's default set). It only reaches the agent through the bundled ConPTY (internal/pty, DEV-008).
var osc7501Reply = []byte("\x1b]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth\x1b\\")

// maxOSCLen caps a buffered OSC body (the spec limits a whole OSC 7501 sequence to 4096 bytes).
const maxOSCLen = 4096

// statusReport is one parsed OSC 7501 report.
type statusReport struct {
	State string // idle | working | done | blocked | error | clear
	ID    string // record path; "" = the program's root record
	Kind  string // with blocked: permission | question | auth
	App   string
	Title string // decoded
	Msg   string // decoded
}

// termSignals is what one chunk contained.
type termSignals struct {
	Queries int            // OSC 7501 feature-detection queries to answer
	Reports []statusReport // valid OSC 7501 reports, in order
	Notify  []string       // generic notifications: "bell", or the OSC 9 / OSC 777 text
}

type scanState uint8

const (
	stGround scanState = iota
	stEsc
	stOSC
	stOSCEsc
)

// termSignalScanner is a byte-level state machine that survives chunk boundaries. Not safe for concurrent
// use; each pill's PTY reader goroutine owns one.
type termSignalScanner struct {
	state    scanState
	osc      []byte
	overflow bool
}

func (s *termSignalScanner) scan(data []byte) termSignals {
	var out termSignals
	for _, b := range data {
		switch s.state {
		case stGround:
			if b == 0x1b {
				s.state = stEsc
			} else if b == 0x07 {
				out.Notify = append(out.Notify, "bell")
			}
		case stEsc:
			switch b {
			case ']':
				s.state, s.osc, s.overflow = stOSC, s.osc[:0], false
			case 0x1b:
				// stay in stEsc
			default:
				s.state = stGround
			}
		case stOSC:
			switch b {
			case 0x07:
				s.finishOSC(&out)
			case 0x1b:
				s.state = stOSCEsc
			default:
				if len(s.osc) < maxOSCLen {
					s.osc = append(s.osc, b)
				} else {
					s.overflow = true
				}
			}
		case stOSCEsc:
			if b == '\\' {
				s.finishOSC(&out)
			} else if b == ']' { // aborted OSC immediately followed by a new one
				s.state, s.osc, s.overflow = stOSC, s.osc[:0], false
			} else {
				s.state = stGround
			}
		}
	}
	return out
}

func (s *termSignalScanner) finishOSC(out *termSignals) {
	s.state = stGround
	if s.overflow {
		return
	}
	body := string(s.osc)
	switch {
	case strings.HasPrefix(body, "7501;"):
		payload := body[len("7501;"):]
		if strings.TrimSpace(payload) == "?" {
			out.Queries++
		} else if r, ok := parseStatusReport(payload); ok {
			out.Reports = append(out.Reports, r)
		}
	case strings.HasPrefix(body, "9;") && !strings.HasPrefix(body, "9;4;"):
		out.Notify = append(out.Notify, body[len("9;"):])
	case strings.HasPrefix(body, "777;notify;"):
		out.Notify = append(out.Notify, body[len("777;notify;"):])
	}
}

var validStates = map[string]bool{"idle": true, "working": true, "done": true, "blocked": true, "error": true, "clear": true}

// parseStatusReport parses "key=value:key=value" per OSC 7501 rev 0.4. Unknown keys are ignored, the last
// repeated key wins, and a report without a recognized state, or with undecodable/control-character
// msg/title, is discarded whole.
func parseStatusReport(payload string) (statusReport, bool) {
	var r statusReport
	for _, pair := range strings.Split(payload, ":") {
		k, v, ok := strings.Cut(pair, "=")
		if !ok {
			continue // malformed pair: skipped
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "state":
			r.State = v
		case "id":
			r.ID = v
		case "kind":
			r.Kind = v
		case "app":
			r.App = v
		case "title", "msg":
			text, ok := decodeStatusText(v)
			if !ok {
				return statusReport{}, false
			}
			if k == "title" {
				r.Title = text
			} else {
				r.Msg = text
			}
		}
	}
	if !validStates[r.State] {
		return statusReport{}, false
	}
	if r.State != "blocked" || (r.Kind != "permission" && r.Kind != "question" && r.Kind != "auth") {
		r.Kind = "" // only meaningful with blocked; unrecognized kinds are treated as absent
	}
	return r, true
}

func decodeStatusText(v string) (string, bool) {
	b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(v, "="))
	if err != nil {
		return "", false
	}
	for _, c := range string(b) {
		if c < 0x20 || c == 0x7f {
			return "", false
		}
	}
	return string(b), true
}

// agentStatusEnv are variables that make agent CLIs report OSC 7501 status (DEV-008).
// Antigravity CLI skips its probe and reports when AGY_CLI_OSC7501=on. Claude Code has no such switch and
// relies on the probe answer, which reaches it through the bundled ConPTY (internal/pty).
var agentStatusEnv = []string{"AGY_CLI_OSC7501=on"}

// pillEnv returns InTerm's environment plus agentStatusEnv. Values the user already set win, so
// AGY_CLI_OSC7501=off in the user's environment still opts out.
func pillEnv(base []string) []string {
	env := append([]string{}, base...)
	for _, kv := range agentStatusEnv {
		key := kv[:strings.IndexByte(kv, '=')+1]
		present := false
		for _, e := range base {
			if len(e) >= len(key) && strings.EqualFold(e[:len(key)], key) {
				present = true
				break
			}
		}
		if !present {
			env = append(env, kv)
		}
	}
	return env
}

func defaultPillEnv() []string { return pillEnv(os.Environ()) }
