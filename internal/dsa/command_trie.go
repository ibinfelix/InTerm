package dsa

import (
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// CommandSource distinguishes persisted user history from dynamically indexed workspace tasks.
type CommandSource string

const (
	SourceHistory CommandSource = "history"
	SourceTask    CommandSource = "task"
)

// QueryMode records which stage of CommandTrie resolved a lookup.
type QueryMode string

const (
	QueryModeNone   QueryMode = "none"
	QueryModePrefix QueryMode = "prefix"
	QueryModeFuzzy  QueryMode = "fuzzy"
)

// CommandEntry stores a command indexed in CommandTrie.
type CommandEntry struct {
	Command   string        `json:"command"`
	Source    CommandSource `json:"source"`
	Frequency int           `json:"frequency"`
	LastUsed  time.Time     `json:"lastUsed"`
}

// CommandSuggestion is a ranked autocomplete candidate with matched character indices.
type CommandSuggestion struct {
	Command        string        `json:"command"`
	Source         CommandSource `json:"source"`
	Frequency      int           `json:"frequency"`
	Score          int           `json:"score"`
	IsPrefix       bool          `json:"isPrefix"`
	MatchedIndices []int         `json:"matchedIndices"`
}

// SearchResult captures the two-stage lookup response for the Blended Pinned Command Dock.
type SearchResult struct {
	Mode        QueryMode           `json:"mode"`
	GhostText   string              `json:"ghostText"`
	Suggestions []CommandSuggestion `json:"suggestions"`
	Steps       int                 `json:"steps"`
}

// CommandTrieStats exposes live read-only instrumentation metrics for FR-11.
type CommandTrieStats struct {
	NodeCount       int       `json:"nodeCount"`
	EntryCount      int       `json:"entryCount"`
	LastQueryMode   QueryMode `json:"lastQueryMode"`
	LastLookupSteps int       `json:"lastLookupSteps"`
	TotalQueries    uint64    `json:"totalQueries"`
	TotalPrefixHits uint64    `json:"totalPrefixHits"`
	TotalFuzzyHits  uint64    `json:"totalFuzzyHits"`
}

type trieNode struct {
	children map[rune]*trieNode
	entry    *CommandEntry
}

// CommandTrie implements a Prefix Tree (Trie) for O(L) exact prefix autocomplete
// paired with a Stage-2 fuzzy matcher (subsequence scoring + bounded Damerau-Levenshtein
// edit-distance) in O(N * L) time.
type CommandTrie struct {
	mu        sync.RWMutex
	root      *trieNode
	nodeCount int
	entries   map[string]*CommandEntry // normalized lowercased command -> entry

	lastQueryMode   QueryMode
	lastLookupSteps int
	totalQueries    uint64
	totalPrefixHits uint64
	totalFuzzyHits  uint64
}

// NewCommandTrie initializes an empty CommandTrie with its root node.
func NewCommandTrie() *CommandTrie {
	return &CommandTrie{
		root:          &trieNode{children: make(map[rune]*trieNode)},
		nodeCount:     1,
		entries:       make(map[string]*CommandEntry),
		lastQueryMode: QueryModeNone,
	}
}

// Insert adds or increments a command in the Trie in O(L) time.
func (ct *CommandTrie) Insert(command string, source CommandSource, frequencyDelta int) {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return
	}
	if source == "" {
		source = SourceHistory
	}
	if frequencyDelta <= 0 {
		frequencyDelta = 1
	}

	ct.insertLocked(trimmed, source, frequencyDelta, time.Now())
}

// LoadEntry restores a persisted history entry with its stored frequency and timestamp.
func (ct *CommandTrie) LoadEntry(entry CommandEntry) {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	trimmed := strings.TrimSpace(entry.Command)
	if trimmed == "" {
		return
	}
	src := entry.Source
	if src == "" {
		src = SourceHistory
	}
	freq := entry.Frequency
	if freq <= 0 {
		freq = 1
	}
	lastUsed := entry.LastUsed
	if lastUsed.IsZero() {
		lastUsed = time.Now()
	}
	ct.insertLocked(trimmed, src, freq, lastUsed)
}

func (ct *CommandTrie) insertLocked(command string, source CommandSource, freqDelta int, ts time.Time) {
	key := strings.ToLower(command)
	curr := ct.root
	for _, r := range []rune(key) {
		next, ok := curr.children[r]
		if !ok {
			next = &trieNode{children: make(map[rune]*trieNode)}
			curr.children[r] = next
			ct.nodeCount++
		}
		curr = next
	}

	if existing, ok := ct.entries[key]; ok {
		existing.Command = command
		existing.Frequency += freqDelta
		if ts.After(existing.LastUsed) {
			existing.LastUsed = ts
		}
		// History entries keep SourceHistory even if also matched by a workspace task.
		if existing.Source != SourceHistory && source == SourceHistory {
			existing.Source = SourceHistory
		}
		curr.entry = existing
		return
	}

	entry := &CommandEntry{
		Command:   command,
		Source:    source,
		Frequency: freqDelta,
		LastUsed:  ts,
	}
	curr.entry = entry
	ct.entries[key] = entry
}

// Remove deletes a command from the Trie and prunes now-empty branches in O(L) time.
func (ct *CommandTrie) Remove(command string) bool {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	return ct.removeLocked(strings.ToLower(strings.TrimSpace(command)))
}

func (ct *CommandTrie) removeLocked(key string) bool {
	if key == "" {
		return false
	}
	if _, ok := ct.entries[key]; !ok {
		return false
	}

	runes := []rune(key)
	path := make([]*trieNode, len(runes)+1)
	path[0] = ct.root
	curr := ct.root
	for i, r := range runes {
		next, ok := curr.children[r]
		if !ok {
			return false
		}
		path[i+1] = next
		curr = next
	}

	curr.entry = nil
	delete(ct.entries, key)

	// Prune unused nodes bottom-up.
	for i := len(runes); i > 0; i-- {
		node := path[i]
		if node.entry != nil || len(node.children) > 0 {
			break
		}
		parent := path[i-1]
		delete(parent.children, runes[i-1])
		ct.nodeCount--
	}
	return true
}

// ReplaceTasks dynamically replaces all SourceTask entries (e.g., `task <label>`)
// when switching workspaces without removing persisted user history.
func (ct *CommandTrie) ReplaceTasks(taskCommands []string) {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	toRemove := make([]string, 0)
	for k, e := range ct.entries {
		if e.Source == SourceTask {
			toRemove = append(toRemove, k)
		}
	}
	for _, k := range toRemove {
		ct.removeLocked(k)
	}

	now := time.Now()
	for _, cmd := range taskCommands {
		trimmed := strings.TrimSpace(cmd)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := ct.entries[key]; exists {
			continue // Do not overwrite existing history entry.
		}
		ct.insertLocked(trimmed, SourceTask, 1, now)
	}
}

// ExportHistory returns all persisted SourceHistory entries sorted by recency/frequency.
func (ct *CommandTrie) ExportHistory() []CommandEntry {
	ct.mu.RLock()
	defer ct.mu.RUnlock()

	out := make([]CommandEntry, 0, len(ct.entries))
	for _, e := range ct.entries {
		if e.Source == SourceHistory {
			out = append(out, *e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LastUsed.Equal(out[j].LastUsed) {
			if out[i].Frequency != out[j].Frequency {
				return out[i].Frequency > out[j].Frequency
			}
			return out[i].Command < out[j].Command
		}
		return out[i].LastUsed.After(out[j].LastUsed)
	})
	return out
}

// Search performs two-stage matching:
//  1. Exact prefix lookup in O(L) via Trie traversal (ranked highest + ghost-text).
//  2. Fuzzy fallback combining subsequence scoring and bounded edit-distance in O(N * L)
//     when no exact prefix match is found or to top up additional suggestions up to limit.
func (ct *CommandTrie) Search(query string, limit int) SearchResult {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	if limit <= 0 {
		limit = 5
	}
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return SearchResult{Mode: QueryModeNone, Suggestions: []CommandSuggestion{}}
	}

	ct.totalQueries++
	lowerQuery := strings.ToLower(trimmed)
	qRunes := []rune(lowerQuery)

	// Stage 1: Exact Prefix Traversal in Trie.
	steps := 0
	curr := ct.root
	prefixFound := true
	for _, r := range qRunes {
		steps++
		next, ok := curr.children[r]
		if !ok {
			prefixFound = false
			break
		}
		curr = next
	}

	prefixMatches := make([]CommandSuggestion, 0)
	seen := make(map[string]struct{})
	if prefixFound {
		var collected []*CommandEntry
		collectSubtree(curr, &collected, &steps)
		for _, entry := range collected {
			indices := make([]int, len(qRunes))
			for i := range qRunes {
				indices[i] = i
			}
			// Exact prefix matches always outrank fuzzy matches.
			score := 10000 + entry.Frequency*10 - len([]rune(entry.Command))
			if strings.HasPrefix(entry.Command, trimmed) {
				score += 50 // Case-exact bonus
			}
			prefixMatches = append(prefixMatches, CommandSuggestion{
				Command:        entry.Command,
				Source:         entry.Source,
				Frequency:      entry.Frequency,
				Score:          score,
				IsPrefix:       true,
				MatchedIndices: indices,
			})
			seen[strings.ToLower(entry.Command)] = struct{}{}
		}
		sortSuggestions(prefixMatches)
	}

	if len(prefixMatches) > 0 {
		ghost := prefixMatches[0].Command
		results := make([]CommandSuggestion, 0, limit)
		for i := 0; i < len(prefixMatches) && len(results) < limit; i++ {
			results = append(results, prefixMatches[i])
		}

		// Optionally populate remaining popover slots with fuzzy matches (ranked below exact prefix).
		if len(results) < limit {
			fuzzyExtra := ct.fuzzyMatchLocked(lowerQuery, seen, &steps)
			for i := 0; i < len(fuzzyExtra) && len(results) < limit; i++ {
				results = append(results, fuzzyExtra[i])
			}
		}

		ct.lastQueryMode = QueryModePrefix
		ct.lastLookupSteps = steps
		ct.totalPrefixHits++
		return SearchResult{
			Mode:        QueryModePrefix,
			GhostText:   ghost,
			Suggestions: results,
			Steps:       steps,
		}
	}

	// Stage 2: Fuzzy Fallback (Subsequence + Bounded Damerau-Levenshtein Edit Distance).
	fuzzyMatches := ct.fuzzyMatchLocked(lowerQuery, seen, &steps)
	if len(fuzzyMatches) > limit {
		fuzzyMatches = fuzzyMatches[:limit]
	}

	ct.lastQueryMode = QueryModeFuzzy
	ct.lastLookupSteps = steps
	ct.totalFuzzyHits++
	return SearchResult{
		Mode:        QueryModeFuzzy,
		GhostText:   "",
		Suggestions: fuzzyMatches,
		Steps:       steps,
	}
}

// Stats returns a read-only live instrumentation snapshot for FR-11.
func (ct *CommandTrie) Stats() CommandTrieStats {
	ct.mu.RLock()
	defer ct.mu.RUnlock()

	return CommandTrieStats{
		NodeCount:       ct.nodeCount,
		EntryCount:      len(ct.entries),
		LastQueryMode:   ct.lastQueryMode,
		LastLookupSteps: ct.lastLookupSteps,
		TotalQueries:    ct.totalQueries,
		TotalPrefixHits: ct.totalPrefixHits,
		TotalFuzzyHits:  ct.totalFuzzyHits,
	}
}

func collectSubtree(node *trieNode, out *[]*CommandEntry, steps *int) {
	if node == nil {
		return
	}
	if node.entry != nil {
		*out = append(*out, node.entry)
	}
	for _, child := range node.children {
		*steps++
		collectSubtree(child, out, steps)
	}
}

func (ct *CommandTrie) fuzzyMatchLocked(lowerQuery string, seen map[string]struct{}, steps *int) []CommandSuggestion {
	qRunes := []rune(lowerQuery)
	if len(qRunes) == 0 {
		return []CommandSuggestion{}
	}

	matches := make([]CommandSuggestion, 0)
	for key, entry := range ct.entries {
		if _, already := seen[key]; already {
			continue
		}
		*steps++
		cRunes := []rune(key)

		bestScore := -1
		var bestIndices []int

		// 2a. Subsequence scoring (e.g., "dnt wtch" -> "dotnet watch").
		if score, indices, ok := scoreSubsequence(qRunes, cRunes); ok {
			bestScore = score
			bestIndices = indices
		}

		// 2b. Bounded Damerau-Levenshtein edit-distance (e.g., "gti st" -> "git status").
		if score, indices, ok := scoreBoundedEditDistance(lowerQuery, key); ok && score > bestScore {
			bestScore = score
			bestIndices = indices
		}

		if bestScore > 0 {
			matches = append(matches, CommandSuggestion{
				Command:        entry.Command,
				Source:         entry.Source,
				Frequency:      entry.Frequency,
				Score:          bestScore,
				IsPrefix:       false,
				MatchedIndices: bestIndices,
			})
		}
	}

	sortSuggestions(matches)
	return matches
}

func sortSuggestions(s []CommandSuggestion) {
	sort.Slice(s, func(i, j int) bool {
		if s[i].IsPrefix != s[j].IsPrefix {
			return s[i].IsPrefix
		}
		if s[i].Score != s[j].Score {
			return s[i].Score > s[j].Score
		}
		if s[i].Frequency != s[j].Frequency {
			return s[i].Frequency > s[j].Frequency
		}
		if len(s[i].Command) != len(s[j].Command) {
			return len(s[i].Command) < len(s[j].Command)
		}
		return s[i].Command < s[j].Command
	})
}

// scoreSubsequence finds an ordered subsequence match favoring word boundaries,
// consecutive matches, and tight spans.
func scoreSubsequence(query, candidate []rune) (int, []int, bool) {
	if len(query) == 0 || len(query) > len(candidate) {
		return 0, nil, false
	}

	indices := make([]int, 0, len(query))
	ci := 0
	for _, qr := range query {
		found := false
		for ci < len(candidate) {
			if candidate[ci] == qr {
				indices = append(indices, ci)
				ci++
				found = true
				break
			}
			ci++
		}
		if !found {
			return 0, nil, false
		}
	}

	score := 500
	for i, pos := range indices {
		if pos == 0 {
			score += 45 // Start-of-command bonus
		} else if isBoundary(candidate[pos-1]) {
			score += 35 // Start-of-word boundary bonus
		}
		if i > 0 {
			gap := pos - indices[i-1]
			if gap == 1 {
				score += 25 // Consecutive character bonus
			} else {
				score -= gap * 2 // Gentle gap penalty
			}
		}
	}

	span := indices[len(indices)-1] - indices[0] + 1
	score -= (span - len(query)) * 3
	score -= (len(candidate) - len(query))
	if score < 1 {
		score = 1
	}
	return score, indices, true
}

func isBoundary(r rune) bool {
	return unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == '\\' || r == '.' || r == ':'
}

// scoreBoundedEditDistance evaluates typo tolerance using Damerau-Levenshtein distance
// across both token-aligned prefixes (e.g., "gti st" -> "git status") and the full prefix window.
func scoreBoundedEditDistance(lowerQuery, lowerCandidate string) (int, []int, bool) {
	qTokens := strings.Fields(lowerQuery)
	cTokens := strings.Fields(lowerCandidate)

	bestScore := -1
	var bestIndices []int

	// Token-aligned prefix edit distance (handles multi-word typos like "gti st" -> "git status").
	if len(qTokens) > 0 && len(qTokens) <= len(cTokens) {
		totalDist := 0
		maxAllowedTotal := maxEditBound(len([]rune(lowerQuery)))
		matched := true
		indices := make([]int, 0, len(lowerQuery))
		searchOffset := 0

		for ti, qt := range qTokens {
			ct := cTokens[ti]
			qtRunes := []rune(qt)
			ctRunes := []rune(ct)

			// Locate token start in candidate rune slice.
			tokStart := findTokenRuneOffset(lowerCandidate, ct, searchOffset)
			if tokStart < 0 {
				matched = false
				break
			}
			searchOffset = tokStart + len(ctRunes)

			// Compare against full candidate token or prefix window matching query token length.
			target := ctRunes
			if len(ctRunes) > len(qtRunes) {
				// For the last query token (or shorter token), compare against prefix window.
				winLen := len(qtRunes)
				target = ctRunes[:winLen]
				// Also check +1 window if a character was omitted.
				d0 := damerauLevenshtein(qtRunes, target)
				d1 := damerauLevenshtein(qtRunes, ctRunes[:minInt(len(ctRunes), winLen+1)])
				if d1 < d0 {
					target = ctRunes[:minInt(len(ctRunes), winLen+1)]
				}
			}

			tokBound := maxEditBound(len(qtRunes))
			dist := damerauLevenshtein(qtRunes, target)
			if dist > tokBound {
				matched = false
				break
			}
			totalDist += dist
			if totalDist > maxAllowedTotal {
				matched = false
				break
			}

			for k := 0; k < len(target); k++ {
				indices = append(indices, tokStart+k)
			}
		}

		if matched {
			score := 480 - totalDist*120 - (len([]rune(lowerCandidate)) - len([]rune(lowerQuery)))
			if score < 1 {
				score = 1
			}
			bestScore = score
			bestIndices = indices
		}
	}

	// Whole-query prefix window edit distance (handles single-token typos like "vtei" -> "vite").
	qRunes := []rune(lowerQuery)
	cRunes := []rune(lowerCandidate)
	bound := maxEditBound(len(qRunes))
	if bound > 0 && len(cRunes) > 0 {
		winLen := minInt(len(cRunes), len(qRunes))
		d := damerauLevenshtein(qRunes, cRunes[:winLen])
		bestWin := winLen
		if len(cRunes) > winLen {
			dPlus := damerauLevenshtein(qRunes, cRunes[:winLen+1])
			if dPlus < d {
				d = dPlus
				bestWin = winLen + 1
			}
		}
		if d <= bound {
			score := 440 - d*120 - (len(cRunes) - len(qRunes))
			if score < 1 {
				score = 1
			}
			if score > bestScore {
				indices := make([]int, bestWin)
				for i := 0; i < bestWin; i++ {
					indices[i] = i
				}
				bestScore = score
				bestIndices = indices
			}
		}
	}

	if bestScore > 0 {
		return bestScore, bestIndices, true
	}
	return 0, nil, false
}

func maxEditBound(length int) int {
	switch {
	case length <= 2:
		return 0
	case length <= 5:
		return 1
	default:
		return 2
	}
}

func findTokenRuneOffset(candidate, token string, fromRune int) int {
	cRunes := []rune(candidate)
	tRunes := []rune(token)
	for i := fromRune; i+len(tRunes) <= len(cRunes); i++ {
		if i > 0 && !unicode.IsSpace(cRunes[i-1]) {
			continue
		}
		match := true
		for j := range tRunes {
			if cRunes[i+j] != tRunes[j] {
				match = false
				break
			}
		}
		if match && (i+len(tRunes) == len(cRunes) || unicode.IsSpace(cRunes[i+len(tRunes)])) {
			return i
		}
	}
	return -1
}

// damerauLevenshtein computes Optimal String Alignment (OSA) edit distance
// treating adjacent character transpositions (e.g., "gti" <-> "git") as cost 1.
func damerauLevenshtein(a, b []rune) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	dp := make([][]int, la+1)
	for i := range dp {
		dp[i] = make([]int, lb+1)
		dp[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		dp[0][j] = j
	}

	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			del := dp[i-1][j] + 1
			ins := dp[i][j-1] + 1
			sub := dp[i-1][j-1] + cost
			best := minInt(del, minInt(ins, sub))
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				trans := dp[i-2][j-2] + 1
				if trans < best {
					best = trans
				}
			}
			dp[i][j] = best
		}
	}
	return dp[la][lb]
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
