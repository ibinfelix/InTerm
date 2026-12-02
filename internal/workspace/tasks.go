package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"interm/internal/dsa"
)

type rawTasksFile struct {
	Version string    `json:"version"`
	Tasks   []rawTask `json:"tasks"`
}

type rawTask struct {
	Label        string          `json:"label"`
	Type         string          `json:"type"`
	Command      string          `json:"command"`
	Args         []any           `json:"args"`
	DependsOn    json.RawMessage `json:"dependsOn"`
	DependsOrder string          `json:"dependsOrder"`
	IsBackground bool            `json:"isBackground"`
	Group        json.RawMessage `json:"group"`
	Options      *struct {
		Cwd string `json:"cwd"`
	} `json:"options"`
}

// ParsedTasks holds the parsed VS Code tasks and any default group task label (FR-13, FR-15).
type ParsedTasks struct {
	Tasks        []dsa.TaskNode `json:"tasks"`
	DefaultLabel string         `json:"defaultLabel,omitempty"`
}

// ParseTasksFile reads and parses a .vscode/tasks.json (JSONC) file with ${workspaceFolder}
// variable substitution into dsa.TaskNode vertices (FR-13).
func ParseTasksFile(tasksJSONPath, workspaceFolder string) (ParsedTasks, error) {
	raw, err := os.ReadFile(tasksJSONPath)
	if err != nil {
		return ParsedTasks{}, err
	}
	return ParseTasksJSONC(raw, workspaceFolder)
}

// ParseTasksJSONC parses JSONC content (supporting // comments, /* */ block comments,
// trailing commas, and ${workspaceFolder} substitution).
func ParseTasksJSONC(data []byte, workspaceFolder string) (ParsedTasks, error) {
	cleanJSON := StripJSONC(string(data))
	var doc rawTasksFile
	if err := json.Unmarshal([]byte(cleanJSON), &doc); err != nil {
		return ParsedTasks{}, fmt.Errorf("parse tasks.json: %w", err)
	}

	out := ParsedTasks{
		Tasks: make([]dsa.TaskNode, 0, len(doc.Tasks)),
	}

	for _, rt := range doc.Tasks {
		label := strings.TrimSpace(rt.Label)
		if label == "" {
			continue
		}

		cmd := substituteWorkspaceVars(rt.Command, workspaceFolder)
		args := make([]string, 0, len(rt.Args))
		for _, a := range rt.Args {
			switch v := a.(type) {
			case string:
				args = append(args, substituteWorkspaceVars(v, workspaceFolder))
			case map[string]any:
				if val, ok := v["value"].(string); ok {
					args = append(args, substituteWorkspaceVars(val, workspaceFolder))
				}
			}
		}

		cwd := workspaceFolder
		if rt.Options != nil && strings.TrimSpace(rt.Options.Cwd) != "" {
			cwd = substituteWorkspaceVars(rt.Options.Cwd, workspaceFolder)
		}

		deps := parseDependsOn(rt.DependsOn)
		dependsOrder := strings.ToLower(strings.TrimSpace(rt.DependsOrder))
		if dependsOrder != "parallel" {
			dependsOrder = "sequence"
		}

		isDefault := parseGroupIsDefault(rt.Group)
		if isDefault && out.DefaultLabel == "" {
			out.DefaultLabel = label
		}

		out.Tasks = append(out.Tasks, dsa.TaskNode{
			Label:        label,
			Command:      cmd,
			Args:         args,
			DependsOn:    deps,
			DependsOrder: dependsOrder,
			IsBackground: rt.IsBackground,
			IsDefault:    isDefault,
			Cwd:          cwd,
		})
	}

	return out, nil
}

// FormatTaskCommand combines a TaskNode's command and args into a runnable PowerShell command line.
func FormatTaskCommand(t dsa.TaskNode) string {
	cmd := strings.TrimSpace(t.Command)
	if len(t.Args) == 0 {
		return cmd
	}
	parts := make([]string, 0, len(t.Args)+1)
	if cmd != "" {
		parts = append(parts, cmd)
	}
	for _, arg := range t.Args {
		if strings.ContainsAny(arg, " \t") && !(strings.HasPrefix(arg, `"`) && strings.HasSuffix(arg, `"`)) {
			parts = append(parts, `"`+strings.ReplaceAll(arg, `"`, `\"`)+`"`)
		} else {
			parts = append(parts, arg)
		}
	}
	return strings.Join(parts, " ")
}

// StripJSONC removes // comments, /* */ comments, and trailing commas outside string literals.
func StripJSONC(input string) string {
	// Stage 1: Strip comments while preserving string literals verbatim.
	var noComments strings.Builder
	noComments.Grow(len(input))

	inString := false
	escaped := false
	inLineComment := false
	inBlockComment := false

	for i := 0; i < len(input); i++ {
		ch := input[i]
		var next byte
		if i+1 < len(input) {
			next = input[i+1]
		}

		if inLineComment {
			if ch == '\n' {
				inLineComment = false
				noComments.WriteByte(ch)
			}
			continue
		}
		if inBlockComment {
			if ch == '*' && next == '/' {
				inBlockComment = false
				i++
			}
			continue
		}
		if inString {
			noComments.WriteByte(ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}

		if ch == '"' {
			inString = true
			noComments.WriteByte(ch)
			continue
		}
		if ch == '/' && next == '/' {
			inLineComment = true
			i++
			continue
		}
		if ch == '/' && next == '*' {
			inBlockComment = true
			i++
			continue
		}
		noComments.WriteByte(ch)
	}

	// Stage 2: Strip trailing commas before '}' or ']' outside string literals.
	s := noComments.String()
	var out strings.Builder
	out.Grow(len(s))

	inString = false
	escaped = false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inString {
			out.WriteByte(ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			out.WriteByte(ch)
			continue
		}
		if ch == ',' {
			// Look ahead past whitespace for '}' or ']'
			j := i + 1
			for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\r' || s[j] == '\n') {
				j++
			}
			if j < len(s) && (s[j] == '}' || s[j] == ']') {
				continue // Skip trailing comma
			}
		}
		out.WriteByte(ch)
	}
	return out.String()
}

func substituteWorkspaceVars(s, workspaceFolder string) string {
	if s == "" || workspaceFolder == "" {
		return s
	}
	return strings.ReplaceAll(s, "${workspaceFolder}", workspaceFolder)
}

func parseDependsOn(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		if strings.TrimSpace(single) != "" {
			return []string{strings.TrimSpace(single)}
		}
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		out := make([]string, 0, len(list))
		for _, item := range list {
			if t := strings.TrimSpace(item); t != "" {
				out = append(out, t)
			}
		}
		return out
	}
	return nil
}

func parseGroupIsDefault(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var obj struct {
		Kind      string `json:"kind"`
		IsDefault bool   `json:"isDefault"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return obj.IsDefault
	}
	return false
}
