package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorTitle  = lipgloss.Color("39")
	colorMuted  = lipgloss.Color("245")
	colorAccent = lipgloss.Color("212")
	colorOK     = lipgloss.Color("42")
	colorSkip   = lipgloss.Color("214")
	colorErr    = lipgloss.Color("196")
	colorBorder = lipgloss.Color("63")

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorTitle)

	mutedStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	tabActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("230")).
			Background(colorAccent).
			Padding(0, 1)

	tabInactiveStyle = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 1)

	itemSelectedStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorAccent)

	itemStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252"))

	errorStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorErr)

	okStyle = lipgloss.NewStyle().
		Foreground(colorOK)

	skipStyle = lipgloss.NewStyle().
			Foreground(colorSkip)

	boxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(1, 2)

	footerStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	stepStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorTitle)
)
