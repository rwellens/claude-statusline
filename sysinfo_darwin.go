package main

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// sampleSystem reads CPU and memory on macOS with ps, sysctl and vm_stat.
func sampleSystem() SystemStats {
	var s SystemStats
	if out, err := commandC("ps", "-A", "-o", "%cpu="); err == nil {
		s.CPU, s.HasCPU = parsePsCPU(string(out), runtime.NumCPU()), true
	}
	memOut, err1 := commandC("sysctl", "-n", "hw.memsize")
	vmOut, err2 := commandC("vm_stat")
	if err1 == nil && err2 == nil {
		if total, err := strconv.ParseUint(strings.TrimSpace(string(memOut)), 10, 64); err == nil {
			s.RAM, s.HasRAM = parseVMStat(string(vmOut), total)
		}
	}
	return s
}

// commandC runs a command in the C locale. A French or German locale prints
// "26,5" instead of "26.5", which would break number parsing.
func commandC(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	return cmd.Output()
}
