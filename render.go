package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// pill is one coloured block of the status line. tail, if set, is appended in
// the same colours but not bold (the effort level after the model name).
type pill struct {
	text, bg, fg string
	tail         string
}

func (p pill) render() string {
	bg, fg := colorSeq(48, p.bg), colorSeq(38, p.fg)
	out := ansiBold + bg + fg + " " + p.text
	if p.tail != "" {
		out += ansiReset + bg + fg + p.tail
	}
	return out + " " + ansiReset
}

// Render builds the status line from the configured segments, in order.
func Render(cfg Config, in Input, now time.Time, sys SystemStats) string {
	var out []string
	for _, name := range cfg.Segments {
		for _, p := range segment(name, cfg, in, now, sys) {
			out = append(out, p.render())
		}
	}
	return strings.Join(out, " ")
}

func segment(name string, cfg Config, in Input, now time.Time, sys SystemStats) []pill {
	c := cfg.Colors
	t := cfg.Thresholds
	switch name {
	case "agent":
		return agentPill(cfg, in)
	case "machine":
		if cfg.Machine.Label != "" {
			return []pill{{text: cfg.Machine.Label, bg: c.Accent, fg: c.AccentText}}
		}
	case "time":
		return []pill{{text: now.Format("15:04"), bg: c.Accent, fg: c.AccentText}}
	case "dir":
		return []pill{{text: shortPath(in.Dir()), bg: c.Pill, fg: c.PillText}}
	case "git":
		if b := gitBranch(in.Dir()); b != "" {
			return []pill{{text: "⎇ " + b, bg: c.Git, fg: c.GitText}}
		}
	case "model":
		return []pill{modelPill(cfg, in)}
	case "cpu":
		if sys.HasCPU {
			return []pill{levelPill(fmt.Sprintf("cpu %.0f%%", sys.CPU), sys.CPU, t.CPU, c)}
		}
	case "ram":
		if sys.HasRAM {
			return []pill{levelPill(fmt.Sprintf("mem %.0f%%", sys.RAM), sys.RAM, t.RAM, c)}
		}
	case "context":
		if v := in.ContextWindow.UsedPercentage; v != nil {
			return []pill{levelPill(fmt.Sprintf("ctx %.0f%%", *v), *v, t.Context, c)}
		}
	case "cost":
		if usd := in.Cost.TotalUSD; usd != nil {
			th := Threshold{Warn: cfg.Costs.WarnUSD, Crit: cfg.Costs.CritUSD}
			return []pill{levelPill(fmt.Sprintf("≈$%.2f", *usd), *usd, th, c)}
		}
	case "quota":
		return quotaPills(cfg, in, now)
	}
	return nil
}

// agentPill names the tool the line runs in, in its own colour, so Claude
// Code and Codex never look alike. The stealth theme keeps a grey pill and
// uses the colour for the text.
func agentPill(cfg Config, in Input) []pill {
	st, ok := cfg.Agents[in.Agent]
	if !ok || st.Label == "" {
		return nil
	}
	if cfg.Theme == "stealth" {
		return []pill{{text: st.Label, bg: cfg.Colors.Pill, fg: st.Color}}
	}
	return []pill{{text: st.Label, bg: st.Color, fg: contrastText(st.Color)}}
}

// levelPill colours a pill by how far value has gone past its thresholds.
func levelPill(text string, value float64, t Threshold, c Colors) pill {
	switch {
	case value >= t.Crit:
		return pill{text: text, bg: c.Crit, fg: c.CritText}
	case value >= t.Warn:
		return pill{text: text, bg: c.Warn, fg: c.WarnText}
	default:
		return pill{text: text, bg: c.Ok, fg: c.OkText}
	}
}

func modelPill(cfg Config, in Input) pill {
	c := cfg.Colors
	name := strings.TrimSpace(strings.SplitN(in.Model.DisplayName, " (", 2)[0])
	if name == "" {
		name = "Claude"
	}
	if cfg.Pricey.matches(name, in.Effort.Level) {
		label := name
		if in.Effort.Level != "" {
			label += " · " + in.Effort.Level
		}
		return pill{text: "⚠ " + label, bg: c.Warn, fg: c.WarnText}
	}
	p := pill{text: name, bg: c.Pill, fg: c.ModelText}
	if in.Effort.Level != "" {
		p.tail = " · " + in.Effort.Level
	}
	return p
}

// quotaPills shows the 5-hour and 7-day windows. Once a window passes its warning
// threshold, the time left before it resets is appended.
func quotaPills(cfg Config, in Input, now time.Time) []pill {
	var out []pill
	windows := []struct {
		label string
		q     *Quota
	}{
		{"5h", in.RateLimits.FiveHour},
		{"7d", in.RateLimits.SevenDay},
	}
	for _, w := range windows {
		if w.q == nil || w.q.UsedPercentage == nil {
			continue
		}
		v := *w.q.UsedPercentage
		text := fmt.Sprintf("%s %.0f%%", w.label, v)
		if v >= cfg.Thresholds.Quota.Warn && w.q.ResetsAt != nil {
			text += " (" + formatRemaining(*w.q.ResetsAt, now) + ")"
		}
		out = append(out, levelPill(text, v, cfg.Thresholds.Quota, cfg.Colors))
	}
	return out
}

// formatRemaining renders the time until a Unix timestamp: 2d3h, 4h05, 12m or now.
func formatRemaining(resetUnix int64, now time.Time) string {
	diff := resetUnix - now.Unix()
	if diff <= 0 {
		return "now"
	}
	d := diff / 86400
	h := (diff % 86400) / 3600
	m := (diff % 3600) / 60
	switch {
	case d > 0:
		return fmt.Sprintf("%dd%dh", d, h)
	case h > 0:
		return fmt.Sprintf("%dh%02d", h, m)
	default:
		return fmt.Sprintf("%dm", m)
	}
}

// shortPath replaces the home directory with ~.
func shortPath(p string) string {
	if p == "" {
		return "?"
	}
	home, _ := os.UserHomeDir()
	if home != "" && (p == home || strings.HasPrefix(p, home+"/")) {
		return "~" + p[len(home):]
	}
	return p
}

func gitBranch(dir string) string {
	if dir == "" {
		return ""
	}
	out, err := exec.Command("git", "-C", dir, "branch", "--show-current").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
