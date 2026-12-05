// Command agent-statusline draws a colour-coded status line for Claude Code
// and Codex, and keeps a local ledger of what each session costs.
package main

import (
	"fmt"
	"io"
	"os"
	"time"
)

const (
	name    = "agent-statusline"
	version = "0.2.0"
)

const usage = name + ` ` + version + `

Usage:
  agent-statusline                    read Claude Code's JSON on stdin, print the status line
  agent-statusline costs [N]          spend per day and machine, last N days (default 7)
  agent-statusline codex              run the Codex status line provider (MCP over stdio)
  agent-statusline codex costs [N]    same as costs, for Codex threads
  agent-statusline version
  agent-statusline help

Configuration: $AGENT_STATUSLINE_CONFIG, or ~/.config/agent-statusline/config.json
`

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "costs":
			os.Exit(runCosts(os.Args[2:], false, os.Stdout, os.Stderr))
		case "codex":
			if len(os.Args) > 2 && os.Args[2] == "costs" {
				os.Exit(runCosts(os.Args[3:], true, os.Stdout, os.Stderr))
			}
			os.Exit(runCodexProvider(os.Stdin, os.Stdout))
		case "version", "-v", "--version":
			fmt.Println(version)
			return
		case "help", "-h", "--help":
			fmt.Print(usage)
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
			os.Exit(2)
		}
	}
	os.Exit(runStatusLine(os.Stdin, os.Stdout, os.Stderr))
}

func runStatusLine(stdin io.Reader, stdout, stderr io.Writer) int {
	in := readInput(stdin)

	cfg, err := LoadConfig(configPath())
	if err != nil {
		fmt.Fprintln(stderr, name+":", err)
	}

	now := time.Now()
	if cfg.Costs.Ledger {
		if err := recordCost(cfg.Costs.Dir, cfg.MachineName(), in, now); err != nil {
			fmt.Fprintln(stderr, name+": cost ledger:", err)
		}
	}

	fmt.Fprint(stdout, Render(cfg, in, now, sampleSystem()))
	return 0
}
