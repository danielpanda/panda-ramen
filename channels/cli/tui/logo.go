package tui

import (
	"os"
	"strings"

	"github.com/ridhomujizat/lana-harness/internal/panda/brand"
)

// logoWidth is the cell width of every logo row.
const logoWidth = brand.Width

// logoWord is the letter-spaced wordmark.
const logoWord = brand.Word

// Logo returns the mark as rows of logoWidth cells. panda: the pixel-art panda
// head of internal/panda/brand, in color unless NO_COLOR is set.
func Logo() []string {
	return brand.Mark(os.Getenv("NO_COLOR") == "")
}

// LogoText returns the mark and the wordmark side by side, for plain command
// output such as `panda --help`.
func LogoText() string {
	mark := Logo()
	var b strings.Builder
	for i, row := range mark {
		b.WriteString("  ")
		b.WriteString(row)
		if i == len(mark)/2 {
			b.WriteString("   ")
			b.WriteString(styleLogoFront.Bold(true).Render(logoWord))
		}
		b.WriteString("\n")
	}
	return b.String()
}
