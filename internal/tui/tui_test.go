package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/andrei/impromptu/internal/scanner"
)

func TestLogoASCII(t *testing.T) {
	expected := `.__                                            __
|__| _____ _____________  ____   _____ _______/  |_ __ __
|  |/     \____ \_  __ \/  _ \ /     \____ \   __\  |  \
|  |  Y Y  \  |_> >  | \(  <_> )  Y Y  \  |_> >  | |  |  /
|__|__|_|  /   __/|__|   \____/|__|_|  /   __/|__| |____/
         \/|__|                      \/|__|`

	if strings.TrimSpace(logoASCII) != expected {
		t.Fatalf("unexpected logo ASCII:\n%s", logoASCII)
	}
}

func TestNewInitialState(t *testing.T) {
	m := New(nil, ".")
	if m.state != stateInput {
		t.Fatalf("expected initial state stateInput, got %d", m.state)
	}
	if !m.textarea.Focused() {
		t.Error("expected textarea to be focused")
	}
}

func TestWindowSizeUpdatesDimensions(t *testing.T) {
	m := New(nil, ".")
	m.updateSizes()

	m2, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	mm := m2.(Model)
	if mm.width != 80 || mm.height != 24 {
		t.Fatalf("expected width=80 height=24, got %dx%d", mm.width, mm.height)
	}
}

func TestScanDoneUpdatesModel(t *testing.T) {
	m := New(nil, ".")
	m2, _ := m.Update(scanMsg{ctx: nil})
	mm := m2.(Model)
	if mm.scanProgress != scanStateDone {
		t.Fatalf("expected scanStateDone, got %d", mm.scanProgress)
	}
}

func TestScanErrorMovesToErrorState(t *testing.T) {
	m := New(nil, ".")
	m2, _ := m.Update(scanMsg{err: errSentinel})
	mm := m2.(Model)
	if mm.scanProgress != scanStateError {
		t.Fatalf("expected scanStateError, got %d", mm.scanProgress)
	}
}

func TestSubmitPromptTransitionsToOptimizing(t *testing.T) {
	m := New(nil, ".")
	m.textarea.SetValue("refactor this")
	m2, cmd := m.submitPrompt()
	mm := m2
	if mm.state != stateOptimizing {
		t.Fatalf("expected stateOptimizing, got %d", mm.state)
	}
	if cmd == nil {
		t.Fatal("expected optimize command")
	}
}

func TestEmptyPromptDoesNotSubmit(t *testing.T) {
	m := New(nil, ".")
	m.textarea.SetValue("   ")
	m2, cmd := m.submitPrompt()
	mm := m2
	if mm.state != stateInput {
		t.Fatalf("expected stateInput, got %d", mm.state)
	}
	if cmd != nil {
		t.Fatal("expected no command for empty prompt")
	}
}

func TestOptimizeDoneTransitionsToResult(t *testing.T) {
	m := New(nil, ".")
	m.state = stateOptimizing
	m2, _ := m.Update(optimizeMsg{done: true})
	mm := m2.(Model)
	if mm.state != stateResult {
		t.Fatalf("expected stateResult, got %d", mm.state)
	}
}

func TestOptimizeErrorTransitionsToError(t *testing.T) {
	m := New(nil, ".")
	m.state = stateOptimizing
	m2, _ := m.Update(optimizeMsg{err: errSentinel})
	mm := m2.(Model)
	if mm.state != stateError {
		t.Fatalf("expected stateError, got %d", mm.state)
	}
	if mm.err == nil {
		t.Fatal("expected error set")
	}
}

func TestResultQuitKey(t *testing.T) {
	m := New(nil, ".")
	m.state = stateResult
	// A zero-value KeyPressMsg.String() is "" so it falls through to viewport
	// update. Use a literal key message that evaluates to "q".
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'q'})
	if cmd == nil {
		t.Fatal("expected command from result key handler")
	}
}

func TestEditReturnsToInput(t *testing.T) {
	m := New(nil, ".")
	m.state = stateResult
	m.prompt = "hello"
	m2, _ := m.Update(tea.KeyPressMsg{Code: 'e'})
	mm := m2.(Model)
	if mm.state != stateInput {
		t.Fatalf("expected stateInput, got %d", mm.state)
	}
	if mm.textarea.Value() != "hello" {
		t.Fatalf("expected textarea preserved prompt, got %q", mm.textarea.Value())
	}
}

func TestErrorQuitKey(t *testing.T) {
	m := New(nil, ".")
	m.state = stateError
	m.err = errSentinel
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'q'})
	if cmd == nil {
		t.Fatal("expected command from error key handler")
	}
}

func TestStatusText(t *testing.T) {
	m := New(nil, ".")
	m.scanProgress = scanStateRunning
	m.scanCount = 7
	if got := m.statusText(); got != "Indexing... 7 files" {
		t.Fatalf("unexpected status: %q", got)
	}

	m.scanProgress = scanStateDone
	m.noteProgress = noteStateRunning
	if got := m.statusText(); got != "Taking notes on 7 files..." {
		t.Fatalf("unexpected status: %q", got)
	}

	m.noteProgress = noteStateDone
	if got := m.statusText(); got != "Notes ready (7 files indexed)" {
		t.Fatalf("unexpected status: %q", got)
	}

	m.noteProgress = noteStateError
	if got := m.statusText(); got != "Indexed 7 files; note-taking failed" {
		t.Fatalf("unexpected status: %q", got)
	}
}

func TestScanDoneStartsSummarize(t *testing.T) {
	m := New(nil, ".")
	m2, cmd := m.Update(scanMsg{ctx: &scanner.ProjectContext{}})
	mm := m2.(Model)
	if mm.scanProgress != scanStateDone {
		t.Fatalf("expected scanStateDone, got %d", mm.scanProgress)
	}
	if mm.noteProgress != noteStateRunning {
		t.Fatalf("expected noteStateRunning, got %d", mm.noteProgress)
	}
	if cmd == nil {
		t.Fatal("expected summarize command after scan")
	}
}

func TestSummarizeDoneUpdatesNotes(t *testing.T) {
	m := New(nil, ".")
	m.noteProgress = noteStateRunning
	m2, _ := m.Update(summarizeMsg{notes: "This is a Go project."})
	mm := m2.(Model)
	if mm.noteProgress != noteStateDone {
		t.Fatalf("expected noteStateDone, got %d", mm.noteProgress)
	}
	if mm.notes != "This is a Go project." {
		t.Fatalf("expected notes set, got %q", mm.notes)
	}
}

func TestOptimizeDoneSetsContent(t *testing.T) {
	m := New(nil, ".")
	m.state = stateOptimizing
	m2, _ := m.Update(optimizeMsg{done: true, content: "improved prompt"})
	mm := m2.(Model)
	if mm.state != stateResult {
		t.Fatalf("expected stateResult, got %d", mm.state)
	}
	if mm.optimized.String() != "improved prompt" {
		t.Fatalf("expected optimized content, got %q", mm.optimized.String())
	}
}

var errSentinel = &testError{}

type testError struct{}

func (e *testError) Error() string { return "test error" }
