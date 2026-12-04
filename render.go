package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// pill is one coloured block of the status line.
type pill struct {
	text, bg, fg string
}

func (p pill) render() string {
	return ansiBold + colorSeq(48, p.bg) + colorSeq(38, p.fg) + " " + p.text + " " + ansiReset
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
	case "machine":
		if cfg.Machine.Label != "" {
			return []pill{{cfg.Machine.Label, c.Accent, c.AccentText}}
		}
	case "time":
		return []pill{{now.Format("15:04"), c.Accent, c.AccentText}}
	case "dir":
		return []pill{{shortPath(in.Dir()), c.Pill, c.PillText}}
	case "git":
		if b := gitBranch(in.Dir()); b != "" {
			return []pill{{"⎇ " + b, c.Git, c.GitText}}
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

// levelPill colours a pill by how far value has gone past its thresholds.
func levelPill(text string, value float64, t Threshold, c Colors) pill {
	switch {
	case value >= t.Crit:
		return pill{text, c.Crit, c.CritText}
	case value >= t.Warn:
		return pill{text, c.Warn, c.WarnText}
	default:
		return pill{text, c.Ok, c.OkText}
	}
}

func modelPill(cfg Config, in Input) pill {
	c := cfg.Colors
	name := strings.TrimSpace(strings.SplitN(in.Model.DisplayName, " (", 2)[0])
	if name == "" {
		name = "Claude"
	}
	label := name
	if in.Effort.Level != "" {
		label += " · " + in.Effort.Level
	}
	if cfg.Pricey.matches(name, in.Effort.Level) {
		return pill{"⚠ " + label, c.Warn, c.WarnText}
	}
	return pill{label, c.Pill, c.PillText}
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
