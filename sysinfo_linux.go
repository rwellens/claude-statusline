package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// sampleSystem reads CPU and memory from /proc.
func sampleSystem() SystemStats {
	var s SystemStats
	s.CPU, s.HasCPU = sampleLinuxCPU()
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		s.RAM, s.HasRAM = parseMeminfo(string(data))
	}
	return s
}

// sampleLinuxCPU compares /proc/stat with the previous call, kept in a small cache file.
// The first call after a reboot has no previous sample, so it reports 0.
func sampleLinuxCPU() (float64, bool) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, false
	}
	first, _, _ := strings.Cut(string(data), "\n")
	total, idle, ok := parseProcStat(first)
	if !ok {
		return 0, false
	}

	cache := filepath.Join(os.TempDir(), fmt.Sprintf("claude-statusline-cpu-%d", os.Getuid()))
	var pct float64
	if prev, err := os.ReadFile(cache); err == nil {
		var pt, pi uint64
		if n, _ := fmt.Sscanf(string(prev), "%d %d", &pt, &pi); n == 2 {
			pct = cpuFromDelta(pt, pi, total, idle)
		}
	}
	_ = os.WriteFile(cache, []byte(fmt.Sprintf("%d %d\n", total, idle)), 0o644)
	return pct, true
}
