package main

// Codex (0.174 and later) draws custom status lines through a stdio MCP
// provider: it advertises a "statusline" entrypoint in tools/list, then reads
// a ui:// resource about once a second, passing the thread snapshot in
// params._meta["com.openai/codex-statusline-state"]. The answer is a JSON UI
// tree. Rows accept a background and text accepts a foreground, both as
// #RRGGBB, so each pill keeps the exact colours of the Claude Code line.
//
// Codex stops polling on an error or after one second, so every failure here
// degrades to a smaller line instead of an error.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const codexStatusURI = "ui://claude-statusline/footer"

// codexState holds the fields of Codex's StatuslineState used here.
type codexState struct {
	Account struct {
		RateLimits []codexRateLimit `json:"rate_limits"`
	} `json:"account"`
	Thread struct {
		ID    string `json:"id"`
		Model struct {
			DisplayName string `json:"display_name"`
			Reasoning   string `json:"reasoning_level"`
		} `json:"model"`
		Workspace struct {
			Cwd string `json:"cwd"`
		} `json:"workspace"`
		Usage struct {
			Context struct {
				UsedPercentage *float64 `json:"used_percentage"`
			} `json:"context"`
			Cost *struct {
				TotalUSD *float64 `json:"total_cost_usd"`
			} `json:"cost"`
		} `json:"usage"`
	} `json:"thread"`
}

type codexRateLimit struct {
	LimitID   string       `json:"limit_id"`
	Primary   *codexWindow `json:"primary_limit"`
	Secondary *codexWindow `json:"secondary_limit"`
}

type codexWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes *int    `json:"window_minutes"`
	ResetsAt      *int64  `json:"resets_at"`
}

func runCodexProvider(stdin io.Reader, stdout io.Writer) int {
	s := bufio.NewScanner(stdin)
	s.Buffer(make([]byte, 64*1024), 4*1024*1024)
	w := bufio.NewWriter(stdout)
	for s.Scan() {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(s.Bytes(), &req) != nil || req.Method == "" || len(req.ID) == 0 {
			continue // invalid line or notification: no answer
		}
		reply := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if result, ok := codexRPC(req.Method, req.Params, time.Now()); ok {
			reply["result"] = result
		} else {
			reply["error"] = map[string]any{"code": -32601, "message": "method not found: " + req.Method}
		}
		data, _ := json.Marshal(reply)
		_, _ = w.Write(append(data, '\n'))
		_ = w.Flush()
	}
	return 0
}

func codexRPC(method string, params json.RawMessage, now time.Time) (any, bool) {
	switch method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{"tools": map[string]any{}, "resources": map[string]any{}},
			"serverInfo":      map[string]any{"name": "claude-statusline", "version": version},
		}, true
	case "ping":
		return map[string]any{}, true
	case "tools/list":
		return map[string]any{"tools": []any{map[string]any{
			"name":        "statusline",
			"title":       "claude-statusline",
			"description": "Colour-coded machine, directory, model, load, context, cost and quota pills.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
			"_meta": map[string]any{"openai/ui": map[string]any{"entrypoints": []any{
				map[string]any{"type": "statusline", "resourceUri": codexStatusURI},
			}}},
		}}}, true
	case "tools/call":
		return map[string]any{"content": []any{map[string]any{
			"type": "text", "text": "The status line resource is " + codexStatusURI + ".",
		}}}, true
	case "resources/list":
		return map[string]any{"resources": []any{map[string]any{
			"name": "footer", "uri": codexStatusURI, "mimeType": "application/json",
		}}}, true
	case "resources/templates/list":
		return map[string]any{"resourceTemplates": []any{}}, true
	case "resources/read":
		var p struct {
			Meta struct {
				State codexState `json:"com.openai/codex-statusline-state"`
			} `json:"_meta"`
		}
		_ = json.Unmarshal(params, &p) // a missing snapshot still renders the local pills
		tree, _ := json.Marshal(codexFooter(p.Meta.State, now))
		return map[string]any{"contents": []any{map[string]any{
			"uri": codexStatusURI, "mimeType": "application/json", "text": string(tree),
		}}}, true
	}
	return nil, false
}

// codexFooter loads the configuration, books the thread's cost and draws the line.
func codexFooter(s codexState, now time.Time) any {
	cfg, _ := LoadConfig(codexConfigPath())
	in := codexInput(s)
	if cfg.Costs.Ledger {
		_ = recordCost(codexLedgerDir(cfg), cfg.MachineName(), in, now)
	}
	return codexTree(cfg, in, now, sampleSystem())
}

// codexInput maps Codex's snapshot onto the Claude Code input the segments read.
func codexInput(s codexState) Input {
	var in Input
	in.SessionID = s.Thread.ID
	in.Cwd = s.Thread.Workspace.Cwd
	in.Model.DisplayName = s.Thread.Model.DisplayName
	if in.Model.DisplayName == "" {
		in.Model.DisplayName = "Codex"
	}
	in.Effort.Level = s.Thread.Model.Reasoning
	in.ContextWindow.UsedPercentage = s.Thread.Usage.Context.UsedPercentage
	if c := s.Thread.Usage.Cost; c != nil {
		in.Cost.TotalUSD = c.TotalUSD
	}
	in.RateLimits.FiveHour, in.RateLimits.SevenDay = codexQuotas(s.Account.RateLimits)
	return in
}

// codexQuotas picks the 5-hour and weekly windows. The "codex" limit wins over
// per-model limits, which only count when it is absent.
func codexQuotas(limits []codexRateLimit) (five, week *Quota) {
	ordered := make([]codexRateLimit, 0, len(limits))
	for _, l := range limits {
		if l.LimitID == "codex" {
			ordered = append([]codexRateLimit{l}, ordered...)
		} else {
			ordered = append(ordered, l)
		}
	}
	for _, l := range ordered {
		for _, w := range []*codexWindow{l.Primary, l.Secondary} {
			if w == nil || w.WindowMinutes == nil {
				continue
			}
			pct := w.UsedPercent
			q := &Quota{UsedPercentage: &pct, ResetsAt: w.ResetsAt}
			switch m := *w.WindowMinutes; {
			case m <= 6*60 && five == nil:
				five = q
			case m >= 6*24*60 && week == nil:
				week = q
			}
		}
	}
	return five, week
}

// codexTree draws the configured segments as Codex UI elements, one coloured
// row per pill, with the same text, colours and weights as the ANSI line.
// Nothing to show gives nil, which clears the footer.
func codexTree(cfg Config, in Input, now time.Time, sys SystemStats) any {
	var pills []any
	for _, name := range cfg.Segments {
		for _, p := range segment(name, cfg, in, now, sys) {
			pills = append(pills, p.codexElement())
		}
	}
	if len(pills) == 0 {
		return nil
	}
	return map[string]any{
		"type":     "row",
		"props":    map[string]any{"gap": 1, "wrap": "wrap"},
		"children": pills,
	}
}

// codexElement mirrors pill.render: bold text, a plain tail, one space of
// padding on each side, all on the pill's background.
func (p pill) codexElement() map[string]any {
	text := func(s string, bold bool) map[string]any {
		props := map[string]any{"preserveWhitespace": true}
		if c, ok := codexColor(p.fg); ok {
			props["color"] = c
		}
		if bold {
			props["weight"] = "bold"
		}
		return map[string]any{"type": "text", "props": props, "children": []any{s}}
	}
	children := []any{text(" "+p.text, true)}
	if p.tail != "" {
		children = append(children, text(p.tail, false))
	}
	children = append(children, text(" ", false))
	props := map[string]any{"gap": 0, "wrap": "nowrap"}
	if c, ok := codexColor(p.bg); ok {
		props["background"] = c
	}
	return map[string]any{"type": "row", "props": props, "children": children}
}

// codexColor normalises a colour to the #rrggbb form Codex requires.
func codexColor(c string) (string, bool) {
	r, g, b, ok := parseHex(c)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("#%02x%02x%02x", r, g, b), true
}

// codexConfigPath: $CODEX_STATUSLINE_CONFIG, else the Claude Code file, so both
// lines share the machine label, colours and segments.
func codexConfigPath() string {
	if p := os.Getenv("CODEX_STATUSLINE_CONFIG"); p != "" {
		return expandHome(p)
	}
	return configPath()
}

// codexLedgerDir keeps Codex threads beside, not inside, the Claude Code ledger.
func codexLedgerDir(cfg Config) string {
	return filepath.Join(cfg.Costs.Dir, "codex")
}
