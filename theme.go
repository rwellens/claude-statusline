package main

import (
	"fmt"
	"strconv"
	"strings"
)

// themes are the built-in palettes. "vibrant" uses coloured pills,
// "stealth" keeps everything grey and quiet, except warnings.
var themes = map[string]Colors{
	"vibrant": {
		Accent: "#585858", AccentText: "#bcbcbc",
		Pill: "#303030", PillText: "#ffffff",
		ModelText: "#8a8a8a",
		Git:       "#5f00af", GitText: "#ffffff",
		Ok: "#27ae60", OkText: "#000000",
		Warn: "#f39c12", WarnText: "#000000",
		Crit: "#e74c3c", CritText: "#ffffff",
	},
	"stealth": {
		Accent: "#121212", AccentText: "#8a8a8a",
		Pill: "#303030", PillText: "#d0d0d0",
		ModelText: "#d0d0d0",
		Git:       "#303030", GitText: "#d0d0d0",
		Ok: "#303030", OkText: "#d0d0d0",
		Warn: "#303030", WarnText: "#ffff00",
		Crit: "#303030", CritText: "#ff5f5f",
	},
}

const (
	ansiReset = "\x1b[0m"
	ansiBold  = "\x1b[1m"
)

// parseHex reads "#RRGGBB". The leading # is optional.
func parseHex(s string) (r, g, b uint8, ok bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v), true
}

// colorSeq returns the 24-bit ANSI sequence: code 38 for text, 48 for background.
// An invalid colour gives an empty sequence, so the text keeps the terminal colour.
func colorSeq(code int, hex string) string {
	r, g, b, ok := parseHex(hex)
	if !ok {
		return ""
	}
	return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", code, r, g, b)
}

// contrastText returns black or white, whichever reads better on the colour.
func contrastText(hex string) string {
	r, g, b, ok := parseHex(hex)
	if !ok {
		return "#ffffff"
	}
	luma := 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
	if luma > 140 {
		return "#000000"
	}
	return "#ffffff"
}
