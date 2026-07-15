package tui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// detectClipboardTool returns the first available clipboard command and the
// arguments it needs to read text from stdin. If neither xclip nor wl-copy is
// available on PATH, it returns an error.
func detectClipboardTool() (cmd string, args []string, err error) {
	tools := []struct {
		cmd  string
		args []string
	}{
		{"xclip", []string{"-selection", "clipboard", "-in"}},
		{"wl-copy", nil},
	}

	for _, t := range tools {
		if _, lookupErr := exec.LookPath(t.cmd); lookupErr == nil {
			return t.cmd, t.args, nil
		}
	}

	return "", nil, fmt.Errorf("no clipboard tool found; install xclip (X11) or wl-copy (Wayland)")
}

// fallbackTempFile writes text to a temp file and returns a message telling the
// user where to find it. It is used when no system clipboard tool is available.
func fallbackTempFile(text string) (string, error) {
	f, err := os.CreateTemp("", "impromptu-*.txt")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	defer f.Close()

	if _, err := f.WriteString(text); err != nil {
		return "", fmt.Errorf("write temp file: %w", err)
	}
	if err := f.Sync(); err != nil {
		return "", fmt.Errorf("sync temp file: %w", err)
	}

	return fmt.Sprintf("Copied to %s; use `cat %s` to paste", f.Name(), f.Name()), nil
}

// CopyToClipboard copies text to the system clipboard using xclip or wl-copy.
// If no supported tool is available, it writes the text to a temporary file and
// returns a descriptive message instead of an error.
func CopyToClipboard(text string) error {
	cmdName, args, err := detectClipboardTool()
	if err != nil {
		msg, fallbackErr := fallbackTempFile(text)
		if fallbackErr != nil {
			return fmt.Errorf("no clipboard tool found and %w", fallbackErr)
		}
		return fmt.Errorf("%s", msg)
	}

	cmd := exec.Command(cmdName, args...)
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("clipboard command %q failed: %w", cmdName, err)
	}
	return nil
}

// ClipboardAvailable reports whether a supported clipboard command is present.
func ClipboardAvailable() bool {
	_, _, err := detectClipboardTool()
	return err == nil
}
