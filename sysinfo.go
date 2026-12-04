package main

import (
	"regexp"
	"strconv"
	"strings"
)

// SystemStats holds CPU and memory use in percent, when the platform can report them.
type SystemStats struct {
	CPU, RAM       float64
	HasCPU, HasRAM bool
}

// The parsers below are platform-neutral so they can be tested on any OS.

var (
	vmPageSize   = regexp.MustCompile(`page size of (\d+) bytes`)
	vmActive     = regexp.MustCompile(`Pages active:\s+(\d+)`)
	vmWired      = regexp.MustCompile(`Pages wired down:\s+(\d+)`)
	vmCompressor = regexp.MustCompile(`Pages occupied by compressor:\s+(\d+)`)
)

// parsePsCPU sums the output of `ps -A -o %cpu=` and divides by the core count.
func parsePsCPU(out string, cores int) float64 {
	if cores < 1 {
		cores = 1
	}
	var sum float64
	for _, f := range strings.Fields(out) {
		if v, err := strconv.ParseFloat(f, 64); err == nil {
			sum += v
		}
	}
	return min(max(sum/float64(cores), 0), 100)
}

// parseVMStat reads `vm_stat` (macOS). Used memory is active + wired + compressed,
// the same figure as "Memory Used" in Activity Monitor.
func parseVMStat(out string, memTotal uint64) (float64, bool) {
	ps := firstUint(vmPageSize, out)
	if ps == 0 || memTotal == 0 {
		return 0, false
	}
	used := (firstUint(vmActive, out) + firstUint(vmWired, out) + firstUint(vmCompressor, out)) * ps
	return min(float64(used)/float64(memTotal)*100, 100), true
}

func firstUint(re *regexp.Regexp, s string) uint64 {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseUint(m[1], 10, 64)
	return v
}

// parseMeminfo reads /proc/meminfo (Linux). Used memory is total minus available.
func parseMeminfo(out string) (float64, bool) {
	var total, avail uint64
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "MemTotal:":
			total, _ = strconv.ParseUint(f[1], 10, 64)
		case "MemAvailable:":
			avail, _ = strconv.ParseUint(f[1], 10, 64)
		}
	}
	if total == 0 || avail > total {
		return 0, false
	}
	return float64(total-avail) / float64(total) * 100, true
}

// parseProcStat reads the aggregate "cpu" line of /proc/stat and returns
// the total and idle jiffies.
func parseProcStat(line string) (total, idle uint64, ok bool) {
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return 0, 0, false
	}
	for _, v := range f[1:] {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return 0, 0, false
		}
		total += n
	}
	idle, _ = strconv.ParseUint(f[4], 10, 64)
	return total, idle, true
}

// cpuFromDelta is the busy share between two /proc/stat samples.
func cpuFromDelta(prevTotal, prevIdle, total, idle uint64) float64 {
	if total <= prevTotal || idle < prevIdle {
		return 0
	}
	dt := total - prevTotal
	di := idle - prevIdle
	return min(float64(dt-di)/float64(dt)*100, 100)
}
