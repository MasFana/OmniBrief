package main

import "github.com/charmbracelet/lipgloss"

var (
	// AppTitleStyle styles the header banner across all screens.
	AppTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("212")).
			Margin(1, 0, 0, 2)

	// ErrorStyle highlights hard errors (red background).
	ErrorStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("196")).
			Foreground(lipgloss.Color("255")).
			Bold(true).
			Padding(0, 2).
			Margin(1, 2, 0, 2)

	// WarningStyle highlights soft warnings (amber text).
	WarningStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("214")).
			Bold(true).
			Margin(0, 0, 0, 2)

	// SuccessStyle confirms positive outcomes (green text).
	SuccessStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("82")).
			Bold(true).
			Margin(0, 0, 0, 2)

	// StatusStyle renders subtle hint text below the title.
	StatusStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241")).
			Italic(true).
			Margin(0, 0, 1, 2)

	// SpinnerStyle colours the loading spinner.
	SpinnerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("212")).
			MarginRight(1)

	// InfoStyle is general informational text.
	InfoStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("250")).
			Margin(0, 0, 0, 2)

	// HelpStyle renders subtle footer key-binding hints.
	HelpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241")).
			Italic(true).
			Padding(0, 2).
			MarginTop(1)

	// ProgressStyle shows incremental progress updates during scraping.
	ProgressStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("117")).
			Margin(0, 0, 0, 4)

	// InputStyle wraps the text input field for adding endpoints.
	InputStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("212")).
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("212")).
			Padding(0, 1)
)
