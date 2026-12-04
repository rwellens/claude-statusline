//go:build !darwin && !linux

package main

// sampleSystem reports nothing on other platforms. The cpu and ram pills stay hidden.
func sampleSystem() SystemStats {
	return SystemStats{}
}
