package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const codexSnapshot = `{
  "account": {"rate_limits": [
    {"limit_id": "gpt-5.5-mini", "limit_name": null,
     "primary_limit": {"used_percent": 99, "window_minutes": 300, "resets_at": null},
     "secondary_limit": null},
    {"limit_id": "codex", "limit_name": null,
     "primary_limit": {"used_percent": 62, "window_minutes": 300, "resets_at": 1764950400},
     "secondary_limit": {"used_percent": 12, "window_minutes": 10080, "resets_at": null}}
  ]},
  "app": {"cli_version": "0.174.0", "display_mode": "standard"},
  "config": {"statusline_items": []},
  "thread": {"id": "019a-thread", "name": null, "agent": {"state": "ready"},
    "model": {"display_name": "gpt-5.5", "provider": "openai", "reasoning_level": "medium"},
    "workspace": {"cwd": "/tmp/project"},
    "usage": {"context": {"used_percentage": 34}, "cost": {"total_cost_usd": 1.234}}}
}`

func TestCodexInput(t *testing.T) {
	var s codexState
	if err := json.Unmarshal([]byte(codexSnapshot), &s); err != nil {
		t.Fatal(err)
	}
	in := codexInput(s)
	if in.SessionID != "019a-thread" || in.Dir() != "/tmp/project" || in.Model.DisplayName != "gpt-5.5" ||
		in.Effort.Level != "medium" || *in.ContextWindow.UsedPercentage != 34 || *in.Cost.TotalUSD != 1.234 {
		t.Errorf("%+v", in)
	}
	if q := in.RateLimits.FiveHour; q == nil || *q.UsedPercentage != 62 || *q.ResetsAt != 1764950400 {
		t.Errorf("five hour %+v (the codex limit must win)", q)
	}
	if q := in.RateLimits.SevenDay; q == nil || *q.UsedPercentage != 12 {
		t.Errorf("seven day %+v", q)
	}
}

func TestCodexTreeKeepsPillColours(t *testing.T) {
	cfg := testConfig(t, func(c *Config) {
		c.Machine.Label = "server"
		c.Machine.Color = "#F5C211"
		c.Segments = []string{"machine", "model", "context"}
	})
	var in Input
	in.Model.DisplayName = "gpt-5.5"
	in.Effort.Level = "medium"
	in.ContextWindow.UsedPercentage = fptr(90)
	b, _ := json.Marshal(codexTree(cfg, in, time.Now(), SystemStats{}))
	got := string(b)
	for _, want := range []string{
		`"background":"#f5c211"`, `"color":"#000000"`, // machine pill, contrast text
		`" server"`, `" gpt-5.5"`, `" · medium"`, // model name bold, effort as tail
		`"color":"#f5c211"`,                                       // model text in the machine colour
		`"background":"#e74c3c"`, `" ctx 90%"`, `"weight":"bold"`, // critical context
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestCodexTreeEmptyIsNull(t *testing.T) {
	cfg := testConfig(t, func(c *Config) { c.Segments = []string{"cost"} })
	if tree := codexTree(cfg, Input{}, time.Now(), SystemStats{}); tree != nil {
		t.Errorf("want nil, got %v", tree)
	}
}

func TestCodexProviderProtocol(t *testing.T) {
	t.Setenv("CODEX_STATUSLINE_CONFIG", t.TempDir()+"/absent.json")
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	read, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "resources/read",
		"params": map[string]any{"uri": codexStatusURI, "_meta": map[string]json.RawMessage{
			"com.openai/codex-statusline-state": json.RawMessage(codexSnapshot),
		}},
	})
	stdin := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		string(read),
		`{"jsonrpc":"2.0","id":4,"method":"nope"}`,
	}, "\n")
	var out bytes.Buffer
	runCodexProvider(strings.NewReader(stdin), &out)
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("%d replies, want 4 (no reply to notifications):\n%s", len(lines), out.String())
	}
	if !strings.Contains(lines[1], `"resourceUri":"`+codexStatusURI+`"`) || !strings.Contains(lines[1], `"type":"statusline"`) {
		t.Errorf("tools/list: %s", lines[1])
	}
	var r struct {
		Result struct {
			Contents []struct {
				MimeType, Text string
			}
		}
	}
	if err := json.Unmarshal([]byte(lines[2]), &r); err != nil || len(r.Result.Contents) != 1 {
		t.Fatalf("resources/read: %s", lines[2])
	}
	c := r.Result.Contents[0]
	if c.MimeType != "application/json" || !strings.Contains(c.Text, "gpt-5.5") || !strings.Contains(c.Text, "5h 62%") {
		t.Errorf("tree: %s", c.Text)
	}
	if !strings.Contains(lines[3], `"error"`) {
		t.Errorf("unknown method: %s", lines[3])
	}
}
