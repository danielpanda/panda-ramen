// Package brand holds panda's name, version and terminal logo: a pixel-art
// panda head next to the P Λ N D Λ wordmark.
package brand

import (
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/term"
)

const (
	// Name is the binary and product name.
	Name = "panda"
	// Word is the letter-spaced wordmark.
	Word = "P Λ N D Λ"
	// Tagline follows the wordmark and the name in help output.
	Tagline = "personal coding agent"
	// Base is the upstream project panda forks.
	Base = "panda"
	// Width is the cell width of every Mark row.
	Width = 18
)

// Version is panda's own version; main.version stays the upstream panda version.
var Version = "1.0.0"

// UpdateCommand updates panda from a panda-ramen checkout (-o panda.exe on
// Windows).
const UpdateCommand = "git fetch upstream && git merge upstream/development && go build -trimpath -o panda ./cmd/panda"

// SelfUpdateOff is why panda refuses panda's self-update: it installs
// upstream panda releases over the running binary.
const SelfUpdateOff = "panda does not self-update: an upstream panda release would replace this binary. " +
	"Merge upstream/development in your panda-ramen checkout and rebuild: " + UpdateCommand + " (-o panda.exe on Windows)"

// pixels is the 18×12 panda head. Two pixel rows make one terminal line.
var pixels = []string{
	"..DDD........DDD..",
	".DDDDD......DDDDD.",
	".DDDDWWWWWWWWDDDD.",
	"..DDWWWWWWWWWWDD..",
	".WWWKKKWWWWKKKWWW.",
	"WWWKKWKWWWWKWKKWWW",
	"WWWKKKWWWWWWKKKWWW",
	"WWWWWWWWKKWWWWWWWW",
	".WWWWWWKWWKWWWWWW.",
	".GWWWWWWWWWWWWWWG.",
	"..GGWWWWWWWWWWGG..",
	"....GGGGGGGGGG....",
}

// palette maps a pixel to its ANSI 256 color; '.' is transparent.
var palette = map[byte]int{'D': 240, 'W': 255, 'G': 250, 'K': 233}

// mono is the silhouette for NO_COLOR and non-terminal output.
var mono = []string{
	" ▄██▄        ▄██▄",
	"██████▄▄▄▄▄▄██████",
	"███▀▀        ▀▀███",
	"█▀  ██▄    ▄██  ▀█",
	"█▄     ▀██▀     ▄█",
	" ▀██▄▄▄▄▄▄▄▄▄▄██▀",
}

const reset = "\x1b[0m"

// Mark returns the panda head as 6 rows. With color each row is half-blocks
// in ANSI 256 colors and ends with a reset; without color it is the
// silhouette, padded to Width cells.
func Mark(color bool) []string {
	if !color {
		rows := make([]string, len(mono))
		for i, row := range mono {
			rows[i] = row + strings.Repeat(" ", Width-len([]rune(row)))
		}
		return rows
	}
	rows := make([]string, len(pixels)/2)
	for i := range rows {
		var b strings.Builder
		top, bottom := pixels[2*i], pixels[2*i+1]
		for x := 0; x < Width; x++ {
			b.WriteString(cell(top[x], bottom[x]))
		}
		b.WriteString(reset)
		rows[i] = b.String()
	}
	return rows
}

// cell draws two stacked pixels in one terminal cell. A transparent top uses
// the lower half-block, so the terminal's own foreground never shows.
func cell(top, bottom byte) string {
	t, tok := palette[top]
	u, uok := palette[bottom]
	switch {
	case !tok && !uok:
		return reset + " "
	case !tok:
		return reset + fg(u) + "▄"
	case !uok:
		return reset + fg(t) + "▀"
	default:
		return reset + fg(t) + bg(u) + "▀"
	}
}

func fg(c int) string { return "\x1b[38;5;" + strconv.Itoa(c) + "m" }
func bg(c int) string { return "\x1b[48;5;" + strconv.Itoa(c) + "m" }

// Logo returns the mark with the wordmark on line 3 and the tagline on line
// 4, indented by two spaces, one row per line.
func Logo(color bool) string {
	word, tagline := Word, Tagline
	if color {
		word = "\x1b[1m" + Word + reset
		tagline = fg(245) + Tagline + reset
	}
	var b strings.Builder
	for i, row := range Mark(color) {
		b.WriteString("  " + row)
		switch i {
		case 2:
			b.WriteString("     " + word)
		case 3:
			b.WriteString("     " + tagline)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// UseColor reports whether f gets the color logo: a terminal, and NO_COLOR
// unset (https://no-color.org).
func UseColor(f *os.File) bool {
	return os.Getenv("NO_COLOR") == "" && term.IsTerminal(f.Fd())
}

// VersionLine renders `panda <Version> (base panda <upstream>[, extra...])`.
func VersionLine(upstream string, extra ...string) string {
	return Name + " " + Version + " (" + strings.Join(append([]string{"base " + Base + " " + upstream}, extra...), ", ") + ")"
}
