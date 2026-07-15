package tui

import (
	"github.com/andrei/impromptu/internal/scanner"
)

// scanState represents the lifecycle of the background scanner.
type scanState int

const (
	scanStateIdle scanState = iota
	scanStateRunning
	scanStateDone
	scanStateError
)

// scanMsg is sent when the scanner produces a ProjectContext or error.
type scanMsg struct {
	ctx *scanner.ProjectContext
	err error
}

// optimizeMsg is sent when the optimizer receives a chunk, finishes, or fails.
type optimizeMsg struct {
	content string
	done    bool
	err     error
}

// savedMsg reports the result of writing optimized.md.
type savedMsg struct {
	path string
	err  error
}

// copiedMsg reports the result of copying to the clipboard.
type copiedMsg struct {
	err error
}

// clearStatusMsg is sent after a short delay to clear a transient status line.
type clearStatusMsg struct{}

// noteState represents the lifecycle of the background project summarizer.
type noteState int

const (
	noteStateIdle noteState = iota
	noteStateRunning
	noteStateDone
	noteStateError
)

// summarizeMsg is sent when the AI finishes summarizing the project into notes.
type summarizeMsg struct {
	notes string
	err   error
}
