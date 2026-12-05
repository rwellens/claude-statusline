package main

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

var ansiSeq = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// plain strips colours and collapses spaces, so tests compare text only.
func plain(s string) string {
	return strings.Join(strings.Fields(ansiSeq.ReplaceAllString(s, "")), " ")
}

// testConfig applies mutate to the defaults and resolves them, as LoadConfig does.
func testConfig(t *testing.T, mutate func(*Config)) Config {
	t.Helper()
	cfg := defaultConfig()
	mutate(&cfg)
	if err := cfg.resolve(); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func fptr(v float64) *float64 { return &v }

func TestRenderTextAndOrder(t *testing.T) {
	cfg := testConfig(t, func(c *Config) {
		c.Machine.Label = "server"
		c.Machine.Color = "#F5C211"
		c.Segments = []string{"machine", "time", "model", "cost", "quota"}
	})
	var in Input
	in.Model.DisplayName = "Opus 4.1 (1M context)"
	in.Effort.Level = "medium"
	in.Cost.TotalUSD = fptr(1.234)
	in.RateLimits.FiveHour = &Quota{UsedPercentage: fptr(42)}
	now := time.Date(2026, 12, 4, 14, 5, 0, 0, time.UTC)

	got := plain(Render(cfg, in, now, SystemStats{}))
	want := "server 14:05 Opus 4.1 · medium ≈$1.23 5h 42%"
	if got != want {
		t.Errorf("Render() = %q, want %q", got, want)
	}
}

func TestPriceyModelGetsWarning(t *testing.T) {
	cfg := testConfig(t, func(c *Config) { c.Segments = []string{"model"} })
	var in Input
	in.Model.DisplayName = "Fable 5.2"
	in.Effort.Level = "low"
	if got := plain(Render(cfg, in, time.Now(), SystemStats{})); got != "⚠ Fable 5.2 · low" {
		t.Errorf("got %q", got)
	}

	in.Model.DisplayName = "Sonnet 5.5"
	in.Effort.Level = "max"
	if got := plain(Render(cfg, in, time.Now(), SystemStats{})); got != "⚠ Sonnet 5.5 · max" {
		t.Errorf("effort rule not applied: got %q", got)
	}
}

func TestLevelThresholds(t *testing.T) {
	c := themes["vibrant"]
	th := Threshold{Warn: 50, Crit: 80}
	cases := []struct {
		value float64
		bg    string
	}{
		{49.9, c.Ok},
		{50, c.Warn},
		{79.9, c.Warn},
		{80, c.Crit},
	}
	for _, tc := range cases {
		if got := levelPill("x", tc.value, th, c).bg; got != tc.bg {
			t.Errorf("value %v: bg %s, want %s", tc.value, got, tc.bg)
		}
	}
}

func TestContrastText(t *testing.T) {
	if got := contrastText("#F5C211"); got != "#000000" {
		t.Errorf("yellow: got %s, want black text", got)
	}
	if got := contrastText("#0796BA"); got != "#ffffff" {
		t.Errorf("blue: got %s, want white text", got)
	}
}

func TestFormatRemaining(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) int64 { return now.Add(d).Unix() }
	cases := map[string]int64{
		"1d2h": at(26 * time.Hour),
		"3h05": at(3*time.Hour + 5*time.Minute),
		"20m":  at(20 * time.Minute),
		"now":  at(-time.Minute),
	}
	for want, ts := range cases {
		if got := formatRemaining(ts, now); got != want {
			t.Errorf("formatRemaining = %q, want %q", got, want)
		}
	}
}

func TestShortPath(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	if got := shortPath("/home/u/project"); got != "~/project" {
		t.Errorf("got %q", got)
	}
	if got := shortPath("/home/ux"); got != "/home/ux" {
		t.Errorf("sibling directory must not be shortened: got %q", got)
	}
	if got := shortPath(""); got != "?" {
		t.Errorf("empty path: got %q", got)
	}
}

func TestAgentPill(t *testing.T) {
	cfg := testConfig(t, func(c *Config) {
		c.Agents = map[string]AgentStyle{"codex": {Color: "#10a37f"}}
	})
	if p := agentPill(cfg, Input{Agent: "claude"}); len(p) != 1 || p[0].text != "Claude" || p[0].bg != "#d97757" {
		t.Errorf("claude %+v", p)
	}
	// An override of the colour alone keeps the default label.
	if p := agentPill(cfg, Input{Agent: "codex"}); len(p) != 1 || p[0].text != "Codex" || p[0].bg != "#10a37f" {
		t.Errorf("codex %+v", p)
	}
	if p := agentPill(cfg, Input{Agent: "other"}); p != nil {
		t.Errorf("unknown agent %+v", p)
	}
	stealth := testConfig(t, func(c *Config) { c.Theme = "stealth" })
	if p := agentPill(stealth, Input{Agent: "claude"}); p[0].bg != stealth.Colors.Pill || p[0].fg != "#d97757" {
		t.Errorf("stealth %+v", p)
	}
}

func TestReadInputIsClaude(t *testing.T) {
	if in := readInput(strings.NewReader(`{}`)); in.Agent != "claude" {
		t.Errorf("agent %q", in.Agent)
	}
}
