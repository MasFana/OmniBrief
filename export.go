package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// ExportCompleteMsg is delivered to the TUI when the summary has been saved.
type ExportCompleteMsg struct {
	Path string
}

// ExportCmd saves the Markdown summary to the user's Desktop.
// If the Desktop directory cannot be found or written, it falls back to the
// home directory.  The file name includes a timestamp so successive exports
// never overwrite each other.
func ExportCmd(markdown string) tea.Cmd {
	return func() tea.Msg {
		home, err := os.UserHomeDir()
		if err != nil {
			return ErrMsg{Err: fmt.Errorf("find home dir: %w", err)}
		}

		timestamp := time.Now().Format("2006-01-02_15-04-05")
		filename := fmt.Sprintf("omnibrief_%s.md", timestamp)

		// Primary target: ~/Desktop/<filename>
		desktopPath := filepath.Join(home, "Desktop", filename)
		if writeErr := atomicWrite(desktopPath, markdown); writeErr == nil {
			return ExportCompleteMsg{Path: desktopPath}
		}

		// Fallback: ~/<filename>
		fallback := filepath.Join(home, filename)
		if writeErr := atomicWrite(fallback, markdown); writeErr != nil {
			return ErrMsg{Err: fmt.Errorf("export failed: %w", writeErr)}
		}
		return ExportCompleteMsg{Path: fallback}
	}
}

// atomicWrite creates (or truncates) the file at path and writes content to it.
func atomicWrite(path, content string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(content)
	return err
}
