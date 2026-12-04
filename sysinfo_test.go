package main

import (
	"math"
	"testing"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestParsePsCPU(t *testing.T) {
	if got := parsePsCPU("50.0\n30.0\n", 2); !approx(got, 40) {
		t.Errorf("got %v, want 40", got)
	}
	if got := parsePsCPU("900\n", 1); got != 100 {
		t.Errorf("should cap at 100, got %v", got)
	}
}

func TestParseVMStat(t *testing.T) {
	out := `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                               100.
Pages active:                            1000.
Pages wired down:                         500.
Pages occupied by compressor:             500.
`
	got, ok := parseVMStat(out, 16384*4000)
	if !ok || !approx(got, 50) {
		t.Errorf("got %v (ok=%v), want 50", got, ok)
	}
}

func TestParseMeminfo(t *testing.T) {
	out := "MemTotal:       1000 kB\nMemFree:         100 kB\nMemAvailable:    250 kB\n"
	got, ok := parseMeminfo(out)
	if !ok || !approx(got, 75) {
		t.Errorf("got %v (ok=%v), want 75", got, ok)
	}
}

func TestParseProcStatAndDelta(t *testing.T) {
	total, idle, ok := parseProcStat("cpu  100 0 100 800 0 0 0 0 0 0")
	if !ok || total != 1000 || idle != 800 {
		t.Fatalf("got total=%d idle=%d ok=%v", total, idle, ok)
	}
	// 200 jiffies passed, 100 of them idle: 50 % busy.
	if got := cpuFromDelta(total, idle, 1200, 900); !approx(got, 50) {
		t.Errorf("cpuFromDelta = %v, want 50", got)
	}
}
