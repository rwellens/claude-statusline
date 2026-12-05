package main

import (
	"encoding/json"
	"io"
)

// Input is the JSON Claude Code writes to the status line command on stdin.
// Only the fields used here are declared. Pointers mark values that may be absent.
type Input struct {
	// Agent is "claude" for Claude Code's JSON, "codex" for a Codex snapshot.
	Agent     string `json:"-"`
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Workspace struct {
		CurrentDir string `json:"current_dir"`
	} `json:"workspace"`
	Model struct {
		DisplayName string `json:"display_name"`
	} `json:"model"`
	Effort struct {
		Level string `json:"level"`
	} `json:"effort"`
	ContextWindow struct {
		UsedPercentage *float64 `json:"used_percentage"`
	} `json:"context_window"`
	RateLimits struct {
		FiveHour *Quota `json:"five_hour"`
		SevenDay *Quota `json:"seven_day"`
	} `json:"rate_limits"`
	// Cost is cumulative for the session, API-equivalent (subagents included).
	Cost struct {
		TotalUSD *float64 `json:"total_cost_usd"`
	} `json:"cost"`
}

// Quota is one rate-limit window.
type Quota struct {
	UsedPercentage *float64 `json:"used_percentage"`
	ResetsAt       *int64   `json:"resets_at"`
}

// readInput never fails: empty or invalid input renders a bare status line.
func readInput(r io.Reader) Input {
	var in Input
	if data, err := io.ReadAll(r); err == nil {
		_ = json.Unmarshal(data, &in)
	}
	in.Agent = "claude"
	return in
}

// Dir returns the working directory reported by Claude Code.
func (in Input) Dir() string {
	if in.Workspace.CurrentDir != "" {
		return in.Workspace.CurrentDir
	}
	return in.Cwd
}
