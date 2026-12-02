package manager

import (
	"regexp"
	"strconv"
	"strings"

	"interm/internal/dsa"
)

var (
	ansiRegex = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

	decisionRegex = regexp.MustCompile(
		`(?i)(\[y/n\]|\[n/y\]|\(yes/no\)|\(y/n\)|\bapprove\b|\ballow\b|press\s+enter|do you want to|would you like to|proceed\?|continue\?)`,
	)

	errorRegex = regexp.MustCompile(
		`(?i)(EADDRINUSE|UnhandledPromiseRejection|FATAL\s+ERROR|\bpanic:\s|Traceback \(most recent call last\)|address already in use)`,
	)

	portRegexes = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(?:https?://)?(?:localhost|127\.0\.0\.1|0\.0\.0\.0|\[::\]):(\d{2,5})\b`),
		regexp.MustCompile(`(?i)listening\s+on\s+(?:port\s+|:)(\d{2,5})\b`),
		regexp.MustCompile(`(?i)running\s+(?:at|on)\s+https?://[^:\s]+:(\d{2,5})\b`),
	}
)

// ScanResult summarizes what was detected in a process's RingBuffer tail.
type ScanResult struct {
	DetectedPort    int
	Urgency         dsa.AttentionPriority
	Reason          string
	NeedsAttention  bool
	IsError         bool
}

// StripANSI removes VT100/ANSI escape sequences so regex scanners inspect clean text.
func StripANSI(s string) string {
	return ansiRegex.ReplaceAllString(s, "")
}

// ScanProcessTail analyzes the recent RingBuffer lines (and current partial line)
// for interactive AI agent decision prompts, errors, and listening ports (FR-6).
func ScanProcessTail(lines []string, partialLine string, idleAfterOutput bool) ScanResult {
	var res ScanResult
	res.Urgency = dsa.PriorityRunning

	all := make([]string, 0, len(lines)+1)
	all = append(all, lines...)
	if strings.TrimSpace(partialLine) != "" {
		all = append(all, partialLine)
	}

	var lastNonEmpty string
	for _, raw := range all {
		clean := strings.TrimSpace(StripANSI(raw))
		if clean == "" {
			continue
		}
		lastNonEmpty = clean

		// Listening port detection
		if port := extractPort(clean); port > 0 {
			res.DetectedPort = port
		}

		// Error cue detection
		if loc := errorRegex.FindString(clean); loc != "" {
			res.IsError = true
			if res.Urgency > dsa.PriorityError {
				res.Urgency = dsa.PriorityError
				res.Reason = loc
				res.NeedsAttention = true
			}
		}
	}

	// Check the most recent lines (last 4 non-empty) for interactive decision prompts
	checked := 0
	for i := len(all) - 1; i >= 0 && checked < 4; i-- {
		clean := strings.TrimSpace(StripANSI(all[i]))
		if clean == "" {
			continue
		}
		checked++
		if loc := decisionRegex.FindString(clean); loc != "" {
			res.Urgency = dsa.PriorityAwaitingDecision
			res.Reason = truncateReason(clean)
			res.NeedsAttention = true
			return res
		}
	}

	// Idle-after-question heuristic (FR-6)
	if idleAfterOutput && lastNonEmpty != "" && strings.HasSuffix(lastNonEmpty, "?") {
		res.Urgency = dsa.PriorityAwaitingDecision
		res.Reason = truncateReason(lastNonEmpty)
		res.NeedsAttention = true
	}

	return res
}

func extractPort(line string) int {
	for _, rx := range portRegexes {
		m := rx.FindStringSubmatch(line)
		if len(m) >= 2 {
			if p, err := strconv.Atoi(m[1]); err == nil && p >= 80 && p <= 65535 {
				return p
			}
		}
	}
	return 0
}

func truncateReason(s string) string {
	if len(s) <= 72 {
		return s
	}
	return s[:69] + "..."
}
