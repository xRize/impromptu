package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/andrei/impromptu/internal/scanner"
)

// logoASCII is a compact ASCII logo for impromptu.
const logoASCII = `
.__                                            __
|__| _____ _____________  ____   _____ _______/  |_ __ __
|  |/     \____ \_  __ \/  _ \ /     \____ \   __\  |  \
|  |  Y Y  \  |_> >  | \(  <_> )  Y Y  \  |_> >  | |  |  /
|__|__|_|  /   __/|__|   \____/|__|_|  /   __/|__| |____/
         \/|__|                      \/|__|
`

// logoMinWidth is the minimum terminal width required to show the ASCII logo.
const logoMinWidth = 38

// renderLogo returns a styled ASCII logo if the terminal is wide enough,
// otherwise a simple text header.
func renderLogo(width int) string {
	logoStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7D56F4"))
	if width >= logoMinWidth {
		return logoStyle.Render(strings.TrimRight(logoASCII, "\n"))
	}
	return logoStyle.Render("impromptu")
}

// renderFilesPanel renders the right-hand panel showing indexed files.
func renderFilesPanel(width, height int, ctx *scanner.ProjectContext, progress scanState, count int) string {
	if width < 3 || height < 3 {
		return ""
	}

	borderStyle := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#7D56F4")).Padding(0, 1)
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7D56F4"))
	itemStyle := lipgloss.NewStyle().Faint(true)
	importantStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFDF5"))

	var b strings.Builder
	switch progress {
	case scanStateRunning, scanStateIdle:
		b.WriteString(titleStyle.Render(fmt.Sprintf("Indexing... (%d)", count)))
	case scanStateDone:
		b.WriteString(titleStyle.Render(fmt.Sprintf("Indexed files (%d)", count)))
	case scanStateError:
		b.WriteString(titleStyle.Render("Indexing failed"))
	}
	b.WriteString("\n\n")

	if ctx == nil || len(ctx.Snippets) == 0 {
		b.WriteString(itemStyle.Render("No files indexed yet."))
		return borderStyle.Width(width).Height(height).Render(b.String())
	}

	// Snippets are already sorted by importance descending.
	ordered := ctx.Snippets
	maxLines := height - 5 // reserve space for title and border
	if maxLines < 1 {
		maxLines = 1
	}

	lineCount := 0
	for _, s := range ordered {
		if lineCount >= maxLines {
			remaining := len(ordered) - maxLines
			if remaining > 0 {
				b.WriteString(itemStyle.Render(fmt.Sprintf("... and %d more", remaining)))
			}
			break
		}
		path := truncateString(s.Path, width-4)
		if s.Importance >= 80 {
			b.WriteString(importantStyle.Render(path))
		} else {
			b.WriteString(itemStyle.Render(path))
		}
		b.WriteString("\n")
		lineCount++
	}

	return borderStyle.Width(width).Height(height).Render(b.String())
}

// truncateString returns s truncated to at most maxLen runes, appending "..." if truncated.
func truncateString(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}
