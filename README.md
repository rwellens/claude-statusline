# agent-statusline

![agent-statusline demo](assets/demo.gif)

![agent-statusline costs summary](assets/costs.gif)

A colour-coded status line for coding agents in the terminal, [Claude Code](https://claude.com/claude-code) and [Codex](https://github.com/openai/codex), written in Go with no dependencies. It shows where you are, which model and effort level you use, how much the session costs, and how close you are to your limits, with the same pills in both tools. It also keeps a local ledger of what each day cost, per machine.

Formerly `claude-statusline`: the old config file, variable and ledger are still read when the new ones are absent.

```
 Claude  laptop  14:05  ~/projects/api  ⎇ main  Opus 5.5 · medium  cpu 12%  mem 55%  ctx 34%  ≈$1.23  5h 42%  7d 18%
```

Each piece is a coloured pill. Green is fine, orange is a warning, red is critical. Each machine can have its own accent colour, so you see at a glance which computer a session runs on.

## Features

- **Which agent**: the first pill names the tool, Claude in Claude's orange, Codex in white, so two identical lines never get mixed up.
- **Per-machine identity**: a label and an accent colour, with the text colour picked for contrast.
- **Two themes**: `vibrant` (coloured pills) and `stealth` (grey and quiet, for work machines).
- **Session cost**: Claude Code's API-equivalent cost, coloured by threshold, with a local ledger you can summarise with `agent-statusline costs`.
- **Quotas**: 5-hour and 7-day windows, with the time left before reset once you pass the warning level.
- **Pricey settings**: a warning pill when you run a model or effort level that burns quota fast. Both lists are configurable.
- **Thresholds**: warning and critical levels for CPU, memory, context, quotas and cost.
- **Ordered segments**: show, hide or reorder any pill.
- **macOS and Linux**: CPU and memory are read natively. Other platforms still work, without those two pills.

## Install

You need Go 1.22 or later:

```sh
go install github.com/rwellens/agent-statusline@latest
```

Or from a checkout:

```sh
git clone https://github.com/rwellens/agent-statusline
cd agent-statusline
go build -o ~/.local/bin/agent-statusline .
```

Then point Claude Code at it in `~/.claude/settings.json`:

```json
{
  "statusLine": {
    "type": "command",
    "command": "agent-statusline"
  }
}
```

The binary must be on your `PATH`, or give Claude Code its full path.

## Codex

Codex 0.174 and later can hand its footer to a status line provider, a small MCP server over stdio. `agent-statusline codex` is one: it reads the thread snapshot Codex sends about once a second and returns the same pills, with the same text, colours and thresholds as in Claude Code.

1. In Codex, enable **Custom status line** in `/experimental`, then restart it.
2. Register the provider, with the binary's absolute path:

   ```sh
   codex mcp add agent-statusline -- ~/go/bin/agent-statusline codex
   ```

3. Start a new conversation, open `/statusline`, choose **Choose a status line provider** and select **agent-statusline**.

It reads the same configuration file as Claude Code, so both lines share the machine label, theme and segments. Set `CODEX_STATUSLINE_CONFIG` to give Codex its own file.

What comes from Codex: model and reasoning level (shown as the effort), directory, context use, thread cost, and the 5-hour and weekly windows of the `codex` rate limit. Machine, time, Git branch, CPU and memory are read locally, as in Claude Code. A field Codex leaves out (the cost, on some plans) simply hides its pill.

Codex threads go to their own ledger, a `codex/` folder inside the configured ledger directory, so Claude Code totals stay unchanged. `agent-statusline codex costs [N]` prints it.

## Configuration

The file is `~/.config/agent-statusline/config.json` by default. Set `AGENT_STATUSLINE_CONFIG` to use another path. Keys you leave out keep their defaults, so a config can be as short as one line.

### Per machine

Each machine has its own config file, so each one can have its own colour and label. Three ready-made examples are in [`examples/`](examples/):

- [`examples/laptop.json`](examples/laptop.json): a blue label.
- [`examples/server.json`](examples/server.json): an orange label, and no context or quota pills.
- [`examples/work.json`](examples/work.json): the stealth theme, with no label.

To set one up, copy an example to `~/.config/agent-statusline/config.json`, then change `label` and `color`. Each machine keeps its own file, so the same dotfiles repository can hold one file per host and link the right one on each machine.

### Reference

```json
{
  "theme": "vibrant",
  "machine": { "label": "laptop", "color": "#0796BA" },
  "colors": { "accent": "#585858" },
  "segments": ["agent", "machine", "time", "dir", "git", "model", "cpu", "ram", "context", "cost", "quota"],
  "thresholds": {
    "cpu":     { "warn": 50, "crit": 80 },
    "ram":     { "warn": 80, "crit": 90 },
    "context": { "warn": 50, "crit": 80 },
    "quota":   { "warn": 50, "crit": 80 }
  },
  "costs": { "ledger": true, "dir": "", "warn_usd": 5, "crit_usd": 20 },
  "pricey": { "efforts": ["high", "xhigh", "max"], "models": ["fable"] }
}
```

| Key | What it does |
| --- | --- |
| `theme` | `vibrant` or `stealth`. Sets every colour the file does not override. |
| `machine.label` | Name shown as the first pill. Empty hides it. Also the name in the cost ledger. |
| `machine.color` | Accent colour, `#RRGGBB`. Used for the machine and time pills. The text colour is chosen for contrast. |
| `colors.*` | Any of `accent`, `accent_text`, `pill`, `pill_text`, `git`, `git_text`, `ok`, `ok_text`, `warn`, `warn_text`, `crit`, `crit_text`. An explicit value beats `machine.color` and the theme. |
| `segments` | Pills to show, in this order. Remove a name to hide it. |
| `thresholds` | Warning and critical levels, in percent. |
| `costs.ledger` | Record spend locally (see below). |
| `costs.dir` | Where the ledger lives. Default: `$XDG_STATE_HOME/agent-statusline/costs`, usually `~/.local/state/agent-statusline/costs`. |
| `costs.warn_usd`, `costs.crit_usd` | Cost colour thresholds, in USD. |
| `pricey.efforts` | Effort levels that get the warning pill. |
| `pricey.models` | Model name fragments that get the warning pill, case-insensitive. |
| `agents.claude`, `agents.codex` | `label` and `color` of the agent pill. Defaults: `Claude` on `#d97757`, `Codex` on `#ffffff`. Give only one of the two to keep the other default. |

Segment names: `agent`, `machine`, `time`, `dir`, `git`, `model`, `cpu`, `ram`, `context`, `cost`, `quota`.

A bad config file does not break the status line. The defaults are used and the error goes to stderr.

## The cost ledger

Claude Code reports a running cost for each session, counting subagents, at API-equivalent prices. On a subscription you are not billed that amount. It is still a useful measure of how much work a session does, and of which machine does most of it.

On each refresh, agent-statusline books the change since the previous refresh on today's date. It writes one JSON file per session to `costs/sessions/`:

```json
{
  "session": "3f2a9c1e",
  "machine": "laptop",
  "cwd": "~/projects/api",
  "total_usd": 2.9,
  "last_usd": 0.4,
  "days": { "2026-12-04": 2.9 },
  "updated": "2026-12-04T14:05:00+01:00"
}
```

Then:

```sh
agent-statusline costs      # last 7 days, one column per machine
agent-statusline costs 30   # last 30 days
```

```
Day               laptop      server       Total
2026-12-03             -       $4.10       $4.10
2026-12-04         $2.90       $6.80       $9.70

Last 7 days: $13.80. All time: $13.80.
```

Things to know:

- The first refresh of a session books its whole cost on that day, even if the session began earlier.
- If a session is resumed and its cost restarts at zero, the new value counts as fresh spend.
- The ledger is per machine. To see the totals of several machines, sync the `costs/sessions/` directory, for example with a shared folder or a git repository.
- Turn it off with `"costs": { "ledger": false }`.

## Development

```sh
go test ./...
go vet ./...
```

The parsers for `ps`, `vm_stat`, `/proc/meminfo` and `/proc/stat` are plain functions with tests, so they run on any platform. Platform code lives in `sysinfo_darwin.go`, `sysinfo_linux.go` and `sysinfo_other.go`.

## Author

Created and maintained by [Renaud Wellens](https://github.com/rwellens).

## Licence

MIT, copyright Renaud Wellens. See [LICENSE](LICENSE).
