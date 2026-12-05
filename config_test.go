package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadConfigOverlaysDefaults(t *testing.T) {
	path := writeConfig(t, `{
		"theme": "stealth",
		"segments": ["time", "cpu"],
		"machine": {"label": "laptop", "color": "#0796BA"}
	}`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Colors.Accent != "#0796BA" {
		t.Errorf("machine colour should be the accent, got %s", cfg.Colors.Accent)
	}
	if cfg.Colors.AccentText != "#ffffff" {
		t.Errorf("accent text should be picked for contrast, got %s", cfg.Colors.AccentText)
	}
	if cfg.Colors.Pill != themes["stealth"].Pill {
		t.Errorf("unset colours should come from the stealth theme, got %s", cfg.Colors.Pill)
	}
	if len(cfg.Segments) != 2 {
		t.Errorf("segments should be replaced, got %v", cfg.Segments)
	}
	if cfg.Thresholds.CPU.Warn != 50 {
		t.Errorf("unset thresholds should keep defaults, got %v", cfg.Thresholds.CPU)
	}
}

func TestExplicitAccentBeatsMachineColour(t *testing.T) {
	path := writeConfig(t, `{"machine": {"color": "#0796BA"}, "colors": {"accent": "#E67E22"}}`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Colors.Accent != "#E67E22" {
		t.Errorf("colors.accent should win, got %s", cfg.Colors.Accent)
	}
}

func TestUnknownThemeFallsBackWithError(t *testing.T) {
	path := writeConfig(t, `{"theme": "neon"}`)
	cfg, err := LoadConfig(path)
	if err == nil {
		t.Fatal("expected an error for an unknown theme")
	}
	if cfg.Colors.Accent != themes["vibrant"].Accent {
		t.Errorf("should fall back to vibrant, got %s", cfg.Colors.Accent)
	}
}

func TestBadJSONFallsBackToDefaults(t *testing.T) {
	path := writeConfig(t, `{"theme": `)
	cfg, err := LoadConfig(path)
	if err == nil {
		t.Fatal("expected a parse error")
	}
	if len(cfg.Segments) != len(defaultSegments) {
		t.Errorf("defaults expected after a parse error, got %v", cfg.Segments)
	}
}

func TestMissingFileIsNotAnError(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil {
		t.Fatalf("missing file should not be an error: %v", err)
	}
	if cfg.Theme != "vibrant" {
		t.Errorf("theme = %q", cfg.Theme)
	}
}

func TestConfigPathFallsBackToLegacyName(t *testing.T) {
	t.Setenv("AGENT_STATUSLINE_CONFIG", "")
	t.Setenv("CLAUDE_STATUSLINE_CONFIG", "")
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	current := filepath.Join(base, "agent-statusline", "config.json")
	legacy := filepath.Join(base, "claude-statusline", "config.json")
	if got := configPath(); got != current {
		t.Fatalf("nothing on disk: %s, want %s", got, current)
	}
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := configPath(); got != legacy {
		t.Fatalf("only the legacy file: %s, want %s", got, legacy)
	}
	t.Setenv("CLAUDE_STATUSLINE_CONFIG", "/x/old.json")
	if got := configPath(); got != "/x/old.json" {
		t.Fatalf("legacy variable: %s", got)
	}
	t.Setenv("AGENT_STATUSLINE_CONFIG", "/x/new.json")
	if got := configPath(); got != "/x/new.json" {
		t.Fatalf("new variable wins: %s", got)
	}
}
