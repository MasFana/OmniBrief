package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	cfg, err := LoadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	apiKey := GetAPIKey(cfg)
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "Error: GEMINI_API_KEY is not configured.")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "  Option A (recommended) — environment variable:")
		fmt.Fprintln(os.Stderr, "    set GEMINI_API_KEY=AIzaSy...")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "  Option B — config file (~/.config/omnibrief/config.yaml):")
		fmt.Fprintln(os.Stderr, `    api_key: "AIzaSy..."`)
		os.Exit(1)
	}

	// Stash the resolved key so commands can always retrieve it from config.
	if cfg.APIKey == "" {
		cfg.APIKey = apiKey
	}

	p := tea.NewProgram(initialModel(cfg), tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running program: %v\n", err)
		os.Exit(1)
	}
}
