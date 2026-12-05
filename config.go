package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Config is read from a JSON file. Keys left out keep their defaults, and
// empty colour values come from the theme preset.
type Config struct {
	Theme      string     `json:"theme"`
	Machine    Machine    `json:"machine"`
	Colors     Colors     `json:"colors"`
	Segments   []string   `json:"segments"`
	Thresholds Thresholds `json:"thresholds"`
	Costs      Costs      `json:"costs"`
	Pricey     Pricey     `json:"pricey"`
	// Agents styles the "agent" pill, keyed by agent: claude, codex.
	Agents map[string]AgentStyle `json:"agents"`
}

// AgentStyle is the label and colour of the pill that names the agent.
type AgentStyle struct {
	Label string `json:"label"`
	Color string `json:"color"`
}

var defaultAgents = map[string]AgentStyle{
	"claude": {Label: "Claude", Color: "#d97757"},
	"codex":  {Label: "Codex", Color: "#ffffff"},
}

// Machine identifies the computer. Each machine can have its own config file.
type Machine struct {
	// Label is the first pill. Empty hides it.
	Label string `json:"label"`
	// Color is the accent colour as "#RRGGBB". The text colour is picked for contrast.
	Color string `json:"color"`
}

// Colors are "#RRGGBB" values. Any empty value is filled from the theme.
type Colors struct {
	Accent     string `json:"accent"`
	AccentText string `json:"accent_text"`
	Pill       string `json:"pill"`
	PillText   string `json:"pill_text"`
	ModelText  string `json:"model_text"`
	Git        string `json:"git"`
	GitText    string `json:"git_text"`
	Ok         string `json:"ok"`
	OkText     string `json:"ok_text"`
	Warn       string `json:"warn"`
	WarnText   string `json:"warn_text"`
	Crit       string `json:"crit"`
	CritText   string `json:"crit_text"`
}

// Threshold: a value at or above Warn is shown as a warning, at or above Crit as critical.
type Threshold struct {
	Warn float64 `json:"warn"`
	Crit float64 `json:"crit"`
}

// Thresholds are in percent, except costs, which are in USD (see Costs).
type Thresholds struct {
	CPU     Threshold `json:"cpu"`
	RAM     Threshold `json:"ram"`
	Context Threshold `json:"context"`
	Quota   Threshold `json:"quota"`
}

// Costs controls the local cost ledger and the colour of the cost pill.
type Costs struct {
	Ledger  bool    `json:"ledger"`
	Dir     string  `json:"dir"`
	WarnUSD float64 `json:"warn_usd"`
	CritUSD float64 `json:"crit_usd"`
}

// Pricey flags settings that burn quota fast. Matching ones get a warning pill.
type Pricey struct {
	Efforts []string `json:"efforts"`
	Models  []string `json:"models"` // case-insensitive substrings of the model name
}

// Segments lists the pills in display order. Remove a name to hide it.
var defaultSegments = []string{
	"agent", "machine", "time", "dir", "git", "model", "cpu", "ram", "context", "cost", "quota",
}

func defaultConfig() Config {
	return Config{
		Theme:    "vibrant",
		Segments: append([]string(nil), defaultSegments...),
		Thresholds: Thresholds{
			CPU:     Threshold{Warn: 50, Crit: 80},
			RAM:     Threshold{Warn: 80, Crit: 90}, // 50 % is normal on a 16 GB Mac
			Context: Threshold{Warn: 50, Crit: 80},
			Quota:   Threshold{Warn: 50, Crit: 80},
		},
		Costs: Costs{Ledger: true, WarnUSD: 5, CritUSD: 20},
		Pricey: Pricey{
			Efforts: []string{"high", "xhigh", "max"},
			Models:  []string{"fable"},
		},
	}
}

// LoadConfig reads path. A missing file is not an error: the defaults apply.
// On a bad file it returns the defaults along with the error.
func LoadConfig(path string) (Config, error) {
	cfg := defaultConfig()
	if path != "" {
		data, err := os.ReadFile(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			cfg.resolve()
			return cfg, err
		default:
			if err := json.Unmarshal(data, &cfg); err != nil {
				cfg = defaultConfig()
				cfg.resolve()
				return cfg, fmt.Errorf("%s: %w", path, err)
			}
		}
	}
	return cfg, cfg.resolve()
}

// resolve fills in colours and paths that the file left empty.
func (c *Config) resolve() error {
	var err error
	preset, ok := themes[c.Theme]
	if !ok {
		err = fmt.Errorf("unknown theme %q, using vibrant", c.Theme)
		preset = themes["vibrant"]
	}

	// The machine colour is the accent, unless colors.accent is set explicitly.
	if c.Colors.Accent == "" && c.Machine.Color != "" {
		c.Colors.Accent = c.Machine.Color
	}
	if c.Colors.AccentText == "" && c.Colors.Accent != "" {
		c.Colors.AccentText = contrastText(c.Colors.Accent)
	}
	// The model name takes the accent colour as text, on the dark model pill.
	if c.Colors.ModelText == "" && c.Colors.Accent != "" {
		c.Colors.ModelText = c.Colors.Accent
	}
	c.Colors.fillFrom(preset)

	agents := map[string]AgentStyle{}
	for k, v := range defaultAgents {
		agents[k] = v
	}
	for k, v := range c.Agents {
		d := agents[k]
		if v.Label != "" {
			d.Label = v.Label
		}
		if v.Color != "" {
			d.Color = v.Color
		}
		agents[k] = d
	}
	c.Agents = agents

	if c.Costs.Dir == "" {
		c.Costs.Dir = defaultLedgerDir()
	} else {
		c.Costs.Dir = expandHome(c.Costs.Dir)
	}
	return err
}

func (c *Colors) fillFrom(p Colors) {
	fill := func(dst *string, src string) {
		if *dst == "" {
			*dst = src
		}
	}
	fill(&c.Accent, p.Accent)
	fill(&c.AccentText, p.AccentText)
	fill(&c.Pill, p.Pill)
	fill(&c.PillText, p.PillText)
	fill(&c.ModelText, p.ModelText)
	fill(&c.Git, p.Git)
	fill(&c.GitText, p.GitText)
	fill(&c.Ok, p.Ok)
	fill(&c.OkText, p.OkText)
	fill(&c.Warn, p.Warn)
	fill(&c.WarnText, p.WarnText)
	fill(&c.Crit, p.Crit)
	fill(&c.CritText, p.CritText)
}

// MachineName is the label used in the cost ledger: the machine label, else the hostname.
func (c Config) MachineName() string {
	if c.Machine.Label != "" {
		return c.Machine.Label
	}
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "unknown"
}

// matches reports whether a model and effort combination should get the warning pill.
func (p Pricey) matches(model, effort string) bool {
	if effort != "" {
		for _, e := range p.Efforts {
			if strings.EqualFold(e, effort) {
				return true
			}
		}
	}
	for _, m := range p.Models {
		if m != "" && strings.Contains(strings.ToLower(model), strings.ToLower(m)) {
			return true
		}
	}
	return false
}

// legacyName is the project's name before 0.2.0. Its variable, config file
// and ledger are still read when the new ones are absent.
const legacyName = "claude-statusline"

// configPath is $AGENT_STATUSLINE_CONFIG (or the older $CLAUDE_STATUSLINE_CONFIG),
// else $XDG_CONFIG_HOME/agent-statusline/config.json.
func configPath() string {
	for _, env := range []string{"AGENT_STATUSLINE_CONFIG", "CLAUDE_STATUSLINE_CONFIG"} {
		if p := os.Getenv(env); p != "" {
			return expandHome(p)
		}
	}
	base := xdgDir("XDG_CONFIG_HOME", ".config")
	return withLegacy(filepath.Join(base, name, "config.json"), filepath.Join(base, legacyName, "config.json"))
}

func defaultLedgerDir() string {
	base := xdgDir("XDG_STATE_HOME", filepath.Join(".local", "state"))
	return withLegacy(filepath.Join(base, name, "costs"), filepath.Join(base, legacyName, "costs"))
}

// withLegacy returns current, unless only the pre-0.2.0 path exists.
func withLegacy(current, legacy string) string {
	if _, err := os.Stat(current); err != nil {
		if _, err := os.Stat(legacy); err == nil {
			return legacy
		}
	}
	return current
}

func xdgDir(env, fallback string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, fallback)
}

func expandHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}
