package manager

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PathSuggestion represents a filesystem path completion for the Blended Command Dock.
type PathSuggestion struct {
	FullCommand string `json:"fullCommand"`
	DisplayName string `json:"displayName"`
	IsDir       bool   `json:"isDir"`
	IsPrefix    bool   `json:"isPrefix"`
}

// PathCompletionResult returns exact ghost-text and ranked path candidates.
type PathCompletionResult struct {
	Active      bool             `json:"active"`
	GhostText   string           `json:"ghostText"`
	Suggestions []PathSuggestion `json:"suggestions"`
}

var pathCommands = map[string]bool{
	"cd":           true,
	"set-location": true,
	"sl":           true,
	"pushd":        true,
	"dir":          true,
	"ls":           true,
	"gci":          true,
	"tree":         true,
	"cat":          true,
	"type":         true,
	"gc":           true,
	"code":         true,
	"explorer":     true,
	"start":        true,
	"rm":           true,
	"del":          true,
	"cp":           true,
	"copy":         true,
	"mv":           true,
	"move":         true,
	"mkdir":        true,
	"md":           true,
}

var dirOnlyCommands = map[string]bool{
	"cd":           true,
	"set-location": true,
	"sl":           true,
	"pushd":        true,
	"tree":         true,
}

// CompletePath provides filesystem path autocompletion for commands like cd, dir, tree,
// or direct executable/directory paths typed into the Command Dock.
func (m *Manager) CompletePath(input string, limit int) PathCompletionResult {
	if limit <= 0 {
		limit = 6
	}
	if strings.TrimSpace(input) == "" {
		return PathCompletionResult{}
	}

	m.mu.RLock()
	cwd := m.cwd
	m.mu.RUnlock()

	return completePathInDir(input, cwd, limit)
}

func completePathInDir(input, cwd string, limit int) PathCompletionResult {
	prefixBefore, rawToken, quoted, cmdHead := splitLastPathToken(input)

	// Activate path completion when:
	// 1. User typed a known path command followed by space (e.g., `cd `, `dir sr`, `tree docs`)
	// 2. OR the current token looks like a path (contains `\`, `/`, `..`, `./`, `.\`, or `:` drive)
	isPathCmd := cmdHead != "" && prefixBefore != "" && pathCommands[cmdHead]
	looksLikePath := strings.ContainsAny(rawToken, `\/:`) || rawToken == "." || rawToken == ".." || strings.HasPrefix(rawToken, "~")

	if !isPathCmd && !looksLikePath {
		return PathCompletionResult{Active: false}
	}

	dirsOnly := dirOnlyCommands[cmdHead]

	// Determine directory to scan and the filename fragment to match
	scanDir, tokenDirPrefix, frag := resolveScanTarget(rawToken, cwd)
	entries, err := os.ReadDir(scanDir)
	if err != nil {
		return PathCompletionResult{Active: true, Suggestions: []PathSuggestion{}}
	}

	lowerFrag := strings.ToLower(frag)
	type candidate struct {
		name      string
		isDir     bool
		isPrefix  bool
	}
	matches := make([]candidate, 0, len(entries))

	for _, entry := range entries {
		name := entry.Name()
		isDir := entry.IsDir()
		if dirsOnly && !isDir {
			continue
		}
		lowerName := strings.ToLower(name)
		if lowerFrag == "" {
			matches = append(matches, candidate{name: name, isDir: isDir, isPrefix: true})
		} else if strings.HasPrefix(lowerName, lowerFrag) {
			matches = append(matches, candidate{name: name, isDir: isDir, isPrefix: true})
		} else if strings.Contains(lowerName, lowerFrag) {
			matches = append(matches, candidate{name: name, isDir: isDir, isPrefix: false})
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].isPrefix != matches[j].isPrefix {
			return matches[i].isPrefix
		}
		if matches[i].isDir != matches[j].isDir {
			return matches[i].isDir // Directories first
		}
		return strings.ToLower(matches[i].name) < strings.ToLower(matches[j].name)
	})

	if len(matches) > limit {
		matches = matches[:limit]
	}

	suggestions := make([]PathSuggestion, 0, len(matches))
	ghost := ""

	for _, c := range matches {
		completed := tokenDirPrefix + c.name
		if c.isDir {
			completed += `\`
		}
		formattedToken := completed
		if quoted || strings.ContainsAny(completed, " \t") {
			formattedToken = `"` + completed + `"`
		}
		fullCmd := prefixBefore + formattedToken
		disp := c.name
		if c.isDir {
			disp += `\`
		}
		suggestions = append(suggestions, PathSuggestion{
			FullCommand: fullCmd,
			DisplayName: disp,
			IsDir:       c.isDir,
			IsPrefix:    c.isPrefix,
		})
		if ghost == "" && c.isPrefix && strings.HasPrefix(strings.ToLower(fullCmd), strings.ToLower(input)) {
			ghost = fullCmd
		}
	}

	return PathCompletionResult{
		Active:      true,
		GhostText:   ghost,
		Suggestions: suggestions,
	}
}

func splitLastPathToken(input string) (prefixBefore, rawToken string, quoted bool, cmdHead string) {
	trimmedLeft := strings.TrimLeft(input, " \t")
	fields := strings.Fields(trimmedLeft)
	if len(fields) > 0 {
		cmdHead = strings.ToLower(fields[0])
	}

	// Find start of last token (respecting open double quote)
	inQuote := false
	tokenStart := 0
	for i := 0; i < len(input); i++ {
		if input[i] == '"' {
			inQuote = !inQuote
		} else if !inQuote && (input[i] == ' ' || input[i] == '\t') {
			tokenStart = i + 1
		}
	}

	prefixBefore = input[:tokenStart]
	raw := input[tokenStart:]
	if strings.HasPrefix(raw, `"`) {
		quoted = true
		raw = strings.TrimPrefix(raw, `"`)
		raw = strings.TrimSuffix(raw, `"`)
	}
	return prefixBefore, raw, quoted, cmdHead
}

func resolveScanTarget(rawToken, cwd string) (scanDir, tokenDirPrefix, frag string) {
	if rawToken == "" {
		return cwd, "", ""
	}

	expanded := rawToken
	if strings.HasPrefix(rawToken, "~/") || strings.HasPrefix(rawToken, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			expanded = filepath.Join(home, rawToken[2:])
		}
	}

	lastSep := strings.LastIndexAny(rawToken, `\/`)
	if lastSep >= 0 {
		tokenDirPrefix = rawToken[:lastSep+1]
		frag = rawToken[lastSep+1:]

		dirPart := expanded[:strings.LastIndexAny(expanded, `\/`)+1]
		if filepath.IsAbs(dirPart) {
			scanDir = filepath.Clean(dirPart)
		} else {
			scanDir = filepath.Clean(filepath.Join(cwd, dirPart))
		}
		return scanDir, tokenDirPrefix, frag
	}

	// Single segment without separator -> scan cwd
	return cwd, "", rawToken
}
