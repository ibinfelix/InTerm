package manager

import (
	"interm/internal/dsa"
	"interm/internal/pty"
)

// EventEmitter abstracts Wails v3 event emission so Manager is cleanly unit-testable.
type EventEmitter func(eventName string, data any)

// ExitPillMode configures FR-4 pill lifecycle on clean exit.
type ExitPillMode string

const (
	ExitPillPersistent       ExitPillMode = "persistent"
	ExitPillAutoDismissClean ExitPillMode = "auto-dismiss-clean"
)

// BackdropMode configures FR-17 window translucency mode.
type BackdropMode string

const (
	BackdropAcrylic   BackdropMode = "acrylic"
	BackdropMica      BackdropMode = "mica"
	BackdropSolidDark BackdropMode = "solid"
)

// ThemeMode configures Light (bright glass) vs Dark appearance (S4).
type ThemeMode string

const (
	ThemeLight ThemeMode = "light"
	ThemeDark  ThemeMode = "dark"
)

// Settings holds persisted user preferences (FR-4, FR-3, FR-17, S4).
type Settings struct {
	ExitPillMode         ExitPillMode `json:"exitPillMode"`
	AutoStackTimeoutMs   int          `json:"autoStackTimeoutMs"`
	InstantStackKeywords []string     `json:"instantStackKeywords"`
	WindowBackdrop       BackdropMode `json:"windowBackdrop"`
	Theme                ThemeMode    `json:"theme"`
	// FlashTaskbarOnAttention flashes the taskbar button while a pill awaits a decision and InTerm is not
	// focused (FR-6, S10). Missing from pre-1.1 settings.json: loads as the default (on).
	FlashTaskbarOnAttention bool `json:"flashTaskbarOnAttention"`
	// AttentionSound plays a short tone when a pill starts waiting for the user (FR-6, DEV-012, S14).
	// The sound is synthesized in the frontend. Missing from older settings.json: loads as on.
	AttentionSound bool `json:"attentionSound"`
	// AttentionTone picks which of the six tones plays (DEV-012, FS7). Missing or unknown: DefaultAttentionTone.
	AttentionTone string `json:"attentionTone"`
	// NewPillView decides whether new pills open maximized in the main pane (FR-21, S11).
	NewPillView NewPillView `json:"newPillView"`
	// AgentSetupPrompted records that the first-launch "connect AI agents" prompt was answered or dismissed
	// (DEV-011, S13). Missing from older settings.json: loads as false, so the prompt shows once.
	AgentSetupPrompted bool `json:"agentSetupPrompted"`
}

// DefaultAttentionTone and attentionTones mirror the tone IDs in frontend/src/sound.ts (DEV-012, FS7).
const DefaultAttentionTone = "pure-tap"

var attentionTones = map[string]bool{
	"pure-tap": true, "marimba-roll": true, "small-bell": true,
	"falling-third": true, "descending-trio": true, "doorbell": true,
}

func normalizeAttentionTone(tone string) string {
	if attentionTones[tone] {
		return tone
	}
	return DefaultAttentionTone
}

// NewPillView is the FR-21 setting: "maximize" (default) or "minimized".
type NewPillView string

const (
	NewPillMaximize  NewPillView = "maximize"
	NewPillMinimized NewPillView = "minimized"
)

// OpenView tells the frontend how to present a newly added pill (FR-21).
const OpenViewMaximize = "maximize"

// DefaultSettings returns the SRS-specified defaults (with Light bright-glass default per S4).
func DefaultSettings() Settings {
	return Settings{
		ExitPillMode:       ExitPillPersistent,
		AutoStackTimeoutMs: 1500,
		InstantStackKeywords: []string{
			"claude",
			"npm run dev",
			"pnpm dev",
			"dotnet watch",
			"vite",
			"uvicorn",
		},
		WindowBackdrop:          BackdropAcrylic,
		Theme:                   ThemeLight,
		FlashTaskbarOnAttention: true,
		AttentionSound:          true,
		AttentionTone:           DefaultAttentionTone,
		NewPillView:             NewPillMaximize,
	}
}

// OutputPayload is emitted over Wails events for both main viewport and stacked processes.
type OutputPayload struct {
	TargetID string `json:"targetId"`           // "main" or processID
	SourceID string `json:"sourceId,omitempty"` // Originating foreground process ID for rollback on pill promotion (S6)
	Data     string `json:"data"`
}

// CommandDonePayload notifies the frontend when a foreground command completes.
type CommandDonePayload struct {
	Command  string `json:"command"`
	ExitCode int    `json:"exitCode"`
	Duration int64  `json:"durationMs"`
}

// ProcessStatePayload wraps ProcessInfo with urgency metadata and optional initial replay snapshot.
type ProcessStatePayload struct {
	Process          dsa.ProcessInfo `json:"process"`
	Urgency          string          `json:"urgency"` // "RUNNING" | "ERROR" | "AWAITING_DECISION" | "CONFLICT"
	UrgencyReason    string          `json:"urgencyReason,omitempty"`
	InitialReplay    string          `json:"initialReplay,omitempty"`
	PromotedFromMain bool            `json:"promotedFromMain,omitempty"`
	OpenView         string          `json:"openView,omitempty"` // "maximize": open in the main pane (FR-21)
	AutoDismissSec   int             `json:"autoDismissSec,omitempty"`
}

// ExecuteResult reports whether a command started, stacked, or hit a collision guardrail.
type ExecuteResult struct {
	Started   bool                `json:"started"`
	Stacked   bool                `json:"stacked"`
	ProcessID string              `json:"processId,omitempty"`
	Collision *dsa.CollisionMatch `json:"collision,omitempty"`
	Error     string              `json:"error,omitempty"`
}

// InitState returns bootstrap data for the frontend on startup.
type InitState struct {
	Cwd       string                `json:"cwd"`
	Shell     pty.ShellResolution   `json:"shell"`
	Processes []ProcessStatePayload `json:"processes"`
	History   []string              `json:"history"`
	Settings  Settings              `json:"settings"`
	Workspace WorkspaceState        `json:"workspace"`
	Version   string                `json:"version"` // "v1.1.0", or "dev" for unstamped builds (BL-009)
}
