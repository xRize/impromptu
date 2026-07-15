package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/andrei/impromptu/internal/ollama"
	"github.com/andrei/impromptu/internal/prompts"
	"github.com/andrei/impromptu/internal/scanner"
)

// State is the top-level UI state machine.
type State int

const (
	stateInput State = iota
	stateOptimizing
	stateResult
	stateError
)

// DefaultSavePath is where SaveToFile writes by default.
const DefaultSavePath = "optimized.md"

// Model is the Bubble Tea model for the impromptu TUI.
type Model struct {
	state State

	// input
	textarea textarea.Model
	prompt   string

	// background scanning
	scanProgress scanState
	scanCtx      *scanner.ProjectContext
	scanErr      error
	scanCount    int

	// background project notes
	noteProgress noteState
	notes        string
	noteErr      error

	// optimization
	spinner    spinner.Model
	optimizing bool
	optimized  strings.Builder

	// result
	viewport viewport.Model

	// error
	err error

	// transient feedback shown on the result screen
	statusLine string

	// dimensions
	width      int
	height     int
	showPanel  bool
	panelWidth int

	// deps
	client *ollama.Client
	dir    string
}

// New creates a fully initialized Model. It focuses the textarea and starts
// background scanning of dir.
func New(client *ollama.Client, dir string) Model {
	ta := textarea.New()
	ta.Placeholder = "Type your prompt here..."
	ta.Focus()

	sp := spinner.New(spinner.WithSpinner(spinner.Dot))

	m := Model{
		state:        stateInput,
		textarea:     ta,
		spinner:      sp,
		client:       client,
		dir:          dir,
		scanProgress: scanStateRunning,
		scanCount:    0,
	}

	if client == nil {
		m.client = ollama.New("", "")
	}

	return m
}

// Init starts the background scanner.
func (m Model) Init() tea.Cmd {
	scanDir := m.dir
	if scanDir == "" {
		scanDir = "."
	}
	return tea.Batch(
		m.textarea.Focus(),
		m.scanCmd(scanDir),
	)
}

// scanCmd returns a command that scans the current directory and sends scanMsg.
func (m Model) scanCmd(dir string) tea.Cmd {
	return func() tea.Msg {
		ctx, err := scanner.Scan(dir)
		return scanMsg{ctx: ctx, err: err}
	}
}

// Update routes messages according to the current state.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.updateSizes()
		return m, nil

	case scanMsg:
		return m.handleScanMsg(msg)

	case summarizeMsg:
		return m.handleSummarizeMsg(msg)

	case optimizeMsg:
		return m.handleOptimizeMsg(msg)

	case savedMsg:
		return m.handleSavedMsg(msg)

	case copiedMsg:
		return m.handleCopiedMsg(msg)

	case clearStatusMsg:
		m.statusLine = ""
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKeyPress(msg)
	}

	// Pass unhandled messages to the active component.
	return m.updateComponents(msg)
}

func (m Model) handleScanMsg(msg scanMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.scanProgress = scanStateError
		m.scanErr = msg.err
		return m, nil
	}
	m.scanProgress = scanStateDone
	m.scanCtx = msg.ctx
	if msg.ctx != nil {
		m.scanCount = len(msg.ctx.Snippets)
	}
	// Start background summarization so the AI can "take notes" while the user types.
	m.noteProgress = noteStateRunning
	return m, m.summarizeCmd()
}

func (m Model) handleOptimizeMsg(msg optimizeMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.state = stateError
		m.err = msg.err
		m.optimizing = false
		return m, nil
	}
	if msg.content != "" {
		m.optimized.WriteString(msg.content)
	}
	if msg.done {
		m.state = stateResult
		m.optimizing = false
		m.viewport.SetContent(m.optimized.String())
		m.viewport.GotoTop()
		return m, nil
	}
	m.viewport.SetContent(m.optimized.String())
	return m, nil
}

func (m Model) handleSavedMsg(msg savedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.state = stateError
		m.err = fmt.Errorf("save %s: %w", msg.path, msg.err)
		return m, nil
	}
	m.statusLine = fmt.Sprintf("Saved to %s", msg.path)
	return m, m.clearStatusCmd()
}

func (m Model) handleCopiedMsg(msg copiedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		// Clipboard fallback returns a message as an error; show it as status.
		m.statusLine = msg.err.Error()
		return m, m.clearStatusCmd()
	}
	m.statusLine = "Copied to clipboard"
	return m, m.clearStatusCmd()
}

func (m Model) clearStatusCmd() tea.Cmd {
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg {
		return clearStatusMsg{}
	})
}

func (m Model) handleSummarizeMsg(msg summarizeMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.noteProgress = noteStateError
		m.noteErr = msg.err
		return m, nil
	}
	m.noteProgress = noteStateDone
	m.notes = msg.notes
	return m, nil
}

func (m Model) handleKeyPress(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch m.state {
	case stateInput:
		return m.handleInputKeyPress(msg)
	case stateResult:
		return m.handleResultKeyPress(msg)
	case stateError:
		return m.handleErrorKeyPress(msg)
	default:
		return m.updateComponents(msg)
	}
}

func (m Model) handleInputKeyPress(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	key := msg.String()

	// Submit on ctrl+enter or f5.
	if key == "ctrl+enter" || key == "f5" {
		return m.submitPrompt()
	}

	// Allow q to quit from input too, but only if textarea is empty.
	if key == "q" && m.textarea.Value() == "" {
		return m, tea.Quit
	}

	// Pass other keys to textarea.
	var cmd tea.Cmd
	m.textarea, cmd = m.textarea.Update(msg)
	return m, cmd
}

func (m Model) handleResultKeyPress(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "q", "esc":
		return m, tea.Quit
	case "s":
		return m, m.saveCmd(DefaultSavePath)
	case "c":
		return m, m.copyCmd()
	case "e":
		return m.editPrompt()
	default:
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd
	}
}

func (m Model) handleErrorKeyPress(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	key := msg.String()

	switch key {
	case "q":
		return m, tea.Quit
	case "esc":
		m.state = stateInput
		m.err = nil
		return m, m.textarea.Focus()
	}
	return m, nil
}

func (m Model) updateComponents(msg tea.Msg) (Model, tea.Cmd) {
	switch m.state {
	case stateInput:
		var cmd tea.Cmd
		m.textarea, cmd = m.textarea.Update(msg)
		return m, cmd
	case stateOptimizing:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case stateResult:
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) submitPrompt() (Model, tea.Cmd) {
	m.prompt = m.textarea.Value()
	if strings.TrimSpace(m.prompt) == "" {
		return m, nil
	}
	m.state = stateOptimizing
	m.optimizing = true
	m.optimized.Reset()
	m.viewport.SetContent("")
	return m, m.optimizeCmd(m.prompt)
}

func (m Model) editPrompt() (Model, tea.Cmd) {
	m.state = stateInput
	m.textarea.SetValue(m.prompt)
	m.optimized.Reset()
	m.viewport.SetContent("")
	m.statusLine = ""
	return m, m.textarea.Focus()
}

func (m Model) summarizeCmd() tea.Cmd {
	return func() tea.Msg {
		if m.scanCtx == nil || len(m.scanCtx.Snippets) == 0 {
			return summarizeMsg{}
		}
		system, user := prompts.SummarizeProject(m.scanCtx)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		var notes strings.Builder
		for chunk := range m.client.Chat(ctx, system, user) {
			if chunk.Err != nil {
				return summarizeMsg{err: chunk.Err}
			}
			if chunk.Done {
				return summarizeMsg{notes: notes.String()}
			}
			notes.WriteString(chunk.Content)
		}
		return summarizeMsg{notes: notes.String()}
	}
}

func (m Model) optimizeCmd(userPrompt string) tea.Cmd {
	return func() tea.Msg {
		notes := m.notes
		if notes == "" && m.scanCtx != nil {
			// Fall back to raw file context if the summarizer has not finished yet.
			notes = m.scanCtx.RenderContext(8000)
		}

		system, user := prompts.OptimizePrompt(notes, userPrompt)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		var optimized strings.Builder
		for chunk := range m.client.Chat(ctx, system, user) {
			if chunk.Err != nil {
				return optimizeMsg{err: chunk.Err}
			}
			if chunk.Done {
				return optimizeMsg{done: true, content: optimized.String()}
			}
			optimized.WriteString(chunk.Content)
		}
		return optimizeMsg{done: true, content: optimized.String()}
	}
}

func (m Model) saveCmd(path string) tea.Cmd {
	return func() tea.Msg {
		content := m.optimized.String()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return savedMsg{path: path, err: err}
		}
		return savedMsg{path: path}
	}
}

func (m Model) copyCmd() tea.Cmd {
	return func() tea.Msg {
		if err := CopyToClipboard(m.optimized.String()); err != nil {
			return copiedMsg{err: err}
		}
		return copiedMsg{}
	}
}

func (m Model) updateSizes() {
	if m.width == 0 || m.height == 0 {
		return
	}

	// Show the files panel only when the terminal is wide enough.
	const minWidthForPanel = 100
	const desiredPanelWidth = 30
	if m.width >= minWidthForPanel {
		m.showPanel = true
		m.panelWidth = desiredPanelWidth
	} else {
		m.showPanel = false
		m.panelWidth = 0
	}

	leftWidth := m.width
	if m.showPanel {
		leftWidth = m.width - m.panelWidth - 1
		if leftWidth < 30 {
			leftWidth = m.width
			m.showPanel = false
			m.panelWidth = 0
		}
	}

	// Leave room for header/footer.
	contentHeight := m.height - 8
	if contentHeight < 3 {
		contentHeight = 3
	}

	m.textarea.SetWidth(leftWidth)
	m.textarea.SetHeight(contentHeight)

	m.viewport.SetWidth(leftWidth)
	m.viewport.SetHeight(contentHeight)
}

// View renders the current screen.
func (m Model) View() tea.View {
	switch m.state {
	case stateInput:
		return tea.NewView(m.inputView())
	case stateOptimizing:
		return tea.NewView(m.optimizingView())
	case stateResult:
		return tea.NewView(m.resultView())
	case stateError:
		return tea.NewView(m.errorView())
	}
	return tea.NewView("")
}

func (m Model) inputView() string {
	var left strings.Builder

	left.WriteString(renderLogo(m.width) + "\n")
	left.WriteString("Type your prompt below. Press ctrl+enter or f5 to optimize.\n\n")

	left.WriteString(m.textarea.View())
	left.WriteString("\n\n")

	status := m.statusText()
	left.WriteString(status)
	left.WriteString("\n")

	footerStyle := lipgloss.NewStyle().Faint(true)
	left.WriteString(footerStyle.Render("ctrl+enter/f5: optimize  |  q: quit"))

	if !m.showPanel {
		return left.String()
	}

	height := m.height
	if height < 10 {
		height = 10
	}
	panel := renderFilesPanel(m.panelWidth, height-2, m.scanCtx, m.scanProgress, m.scanCount)
	return lipgloss.JoinHorizontal(lipgloss.Top, left.String(), " ", panel)
}

func (m Model) optimizingView() string {
	var b strings.Builder
	b.WriteString(m.spinner.View())
	b.WriteString(" Improving prompt...")
	return b.String()
}

func (m Model) resultView() string {
	var left strings.Builder

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7D56F4"))
	left.WriteString(headerStyle.Render("Optimized prompt") + "\n\n")

	left.WriteString(m.viewport.View())
	left.WriteString("\n\n")

	if m.statusLine != "" {
		statusStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#04B575"))
		left.WriteString(statusStyle.Render(m.statusLine))
		left.WriteString("\n")
	}

	footerStyle := lipgloss.NewStyle().Faint(true)
	left.WriteString(footerStyle.Render("s: save  |  c: copy  |  e: edit  |  q/esc: quit"))

	if !m.showPanel {
		return left.String()
	}

	height := m.height
	if height < 10 {
		height = 10
	}
	panel := renderFilesPanel(m.panelWidth, height-2, m.scanCtx, m.scanProgress, m.scanCount)
	return lipgloss.JoinHorizontal(lipgloss.Top, left.String(), " ", panel)
}

func (m Model) errorView() string {
	var b strings.Builder

	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FF5F5F"))
	b.WriteString(titleStyle.Render("Error") + "\n\n")

	if m.err != nil {
		b.WriteString(m.err.Error())
	}

	b.WriteString("\n\n")
	footerStyle := lipgloss.NewStyle().Faint(true)
	b.WriteString(footerStyle.Render("q: quit  |  esc: go back"))

	return b.String()
}

func (m Model) statusText() string {
	if m.scanProgress == scanStateError {
		return "Indexing failed"
	}
	if m.scanProgress == scanStateIdle || m.scanProgress == scanStateRunning {
		return fmt.Sprintf("Indexing... %d files", m.scanCount)
	}

	// scan is done; reflect note-taking state
	switch m.noteProgress {
	case noteStateIdle:
		return fmt.Sprintf("Indexed %d files", m.scanCount)
	case noteStateRunning:
		return fmt.Sprintf("Taking notes on %d files...", m.scanCount)
	case noteStateDone:
		return fmt.Sprintf("Notes ready (%d files indexed)", m.scanCount)
	case noteStateError:
		return fmt.Sprintf("Indexed %d files; note-taking failed", m.scanCount)
	}
	return ""
}
