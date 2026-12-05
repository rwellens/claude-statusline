package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"
)

// sessionRecord is one file in <ledger>/sessions/, one per Claude Code session.
type sessionRecord struct {
	Session  string             `json:"session"`
	Machine  string             `json:"machine"`
	Cwd      string             `json:"cwd"`
	TotalUSD float64            `json:"total_usd"`
	LastUSD  float64            `json:"last_usd"` // Claude's cumulative figure at the last refresh
	Days     map[string]float64 `json:"days"`     // USD booked per local day, YYYY-MM-DD
	Updated  string             `json:"updated"`
}

var validSessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// recordCost books the spend since the last refresh on today's date.
//
// Claude Code reports one cumulative cost per session. Each refresh books the
// difference with the previous value. A lower value means the session was resumed
// and started again at zero, so the whole value counts as new spend.
//
// Limitation: the first refresh of a session books its entire cost on that day,
// even if the session started earlier.
func recordCost(dir, machine string, in Input, now time.Time) error {
	if in.SessionID == "" || in.Cost.TotalUSD == nil {
		return nil
	}
	if !validSessionID.MatchString(in.SessionID) {
		return fmt.Errorf("unexpected session id %q", in.SessionID)
	}
	sessions := filepath.Join(dir, "sessions")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		return err
	}
	path := filepath.Join(sessions, in.SessionID+".json")

	rec := sessionRecord{Session: in.SessionID}
	if data, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(data, &rec) != nil {
			rec = sessionRecord{Session: in.SessionID} // corrupt record: start again
		}
	}

	cost := *in.Cost.TotalUSD
	delta := cost - rec.LastUSD
	if delta < 0 {
		delta = cost
	}
	if delta == 0 && rec.Updated != "" {
		return nil
	}

	if rec.Days == nil {
		rec.Days = map[string]float64{}
	}
	rec.Days[now.Format("2006-01-02")] += delta
	rec.TotalUSD += delta
	rec.LastUSD = cost
	rec.Machine = machine
	rec.Cwd = shortPath(in.Dir())
	rec.Updated = now.Format(time.RFC3339)

	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ledger is the sum of all session records.
type ledger struct {
	days     map[string]map[string]float64 // day -> machine -> USD
	machines map[string]bool
	allTime  float64
}

func loadLedger(dir string) (ledger, error) {
	l := ledger{days: map[string]map[string]float64{}, machines: map[string]bool{}}
	entries, err := os.ReadDir(filepath.Join(dir, "sessions"))
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "sessions", e.Name()))
		if err != nil {
			continue
		}
		var rec sessionRecord
		if json.Unmarshal(data, &rec) != nil {
			continue
		}
		machine := rec.Machine
		if machine == "" {
			machine = "unknown"
		}
		l.machines[machine] = true
		l.allTime += rec.TotalUSD
		for day, usd := range rec.Days {
			if l.days[day] == nil {
				l.days[day] = map[string]float64{}
			}
			l.days[day][machine] += usd
		}
	}
	return l, nil
}

// runCosts prints spend per day and per machine for the last N days, from the
// Claude Code ledger or, with codex, from the Codex one.
func runCosts(args []string, codex bool, stdout, stderr io.Writer) int {
	days := 7
	if len(args) > 0 {
		n, err := strconv.Atoi(args[0])
		if err != nil || n < 1 {
			fmt.Fprintln(stderr, "usage: claude-statusline costs [days]")
			return 2
		}
		days = n
	}

	cfg, err := LoadConfig(configPath())
	if err != nil {
		fmt.Fprintln(stderr, "claude-statusline:", err)
	}
	if codex {
		cfg.Costs.Dir = codexLedgerDir(cfg)
	}
	if !cfg.Costs.Ledger {
		fmt.Fprintln(stdout, "The cost ledger is disabled (costs.ledger is false).")
		return 0
	}
	l, err := loadLedger(cfg.Costs.Dir)
	if err != nil {
		fmt.Fprintln(stderr, "claude-statusline:", err)
		return 1
	}

	machines := make([]string, 0, len(l.machines))
	for m := range l.machines {
		machines = append(machines, m)
	}
	sort.Strings(machines)

	const width = 12
	fmt.Fprintf(stdout, "%-12s", "Day")
	for _, m := range machines {
		fmt.Fprintf(stdout, "%*s", width, m)
	}
	fmt.Fprintf(stdout, "%*s\n", width, "Total")

	now := time.Now()
	var sum float64
	for i := days - 1; i >= 0; i-- {
		day := now.AddDate(0, 0, -i).Format("2006-01-02")
		row := l.days[day]
		var total float64
		fmt.Fprintf(stdout, "%-12s", day)
		for _, m := range machines {
			total += row[m]
			fmt.Fprintf(stdout, "%*s", width, usd(row[m]))
		}
		fmt.Fprintf(stdout, "%*s\n", width, usd(total))
		sum += total
	}

	fmt.Fprintf(stdout, "\nLast %d days: %s. All time: %s.\n", days, usd(sum), usd(l.allTime))
	source := "Claude Code"
	if codex {
		source = "Codex"
	}
	fmt.Fprintf(stdout, "Amounts are API-equivalent estimates from %s, not what a subscription bills.\n", source)
	return 0
}

func usd(v float64) string {
	if v == 0 {
		return "-"
	}
	return fmt.Sprintf("$%.2f", v)
}
