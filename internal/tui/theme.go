package tui

import "github.com/charmbracelet/lipgloss"

// Colour palette — opinionated dark-first, readable in 256-colour terminals.
var (
	clrPurple  = lipgloss.Color("135") // agent / header accent
	clrBlue    = lipgloss.Color("75")  // user label
	clrGreen   = lipgloss.Color("78")  // ready / search-on
	clrYellow  = lipgloss.Color("214") // warning / streaming
	clrRed     = lipgloss.Color("196") // error / bar >80%
	clrDim     = lipgloss.Color("240") // muted text
	clrBorder  = lipgloss.Color("238") // divider lines
	clrTool    = lipgloss.Color("220") // tool call row
	clrMint    = lipgloss.Color("122") // assistant label
)

var (
	headerStyle = lipgloss.NewStyle().
			Foreground(clrPurple).
			Bold(true)

	dividerStyle = lipgloss.NewStyle().
			Foreground(clrBorder)

	userLabelStyle = lipgloss.NewStyle().
			Foreground(clrBlue).
			Bold(true)

	assistantLabelStyle = lipgloss.NewStyle().
				Foreground(clrMint).
				Bold(true)

	toolRowStyle = lipgloss.NewStyle().
			Foreground(clrTool)

	errorBoxStyle = lipgloss.NewStyle().
			Foreground(clrRed).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(clrRed).
			Padding(0, 1)

	statusAgentStyle = lipgloss.NewStyle().
				Foreground(clrPurple).
				Bold(true)

	statusModelStyle = lipgloss.NewStyle().
				Foreground(clrDim)

	statusSearchOnStyle = lipgloss.NewStyle().
				Foreground(clrGreen)

	statusSearchOffStyle = lipgloss.NewStyle().
				Foreground(clrDim)

	statusReadyStyle = lipgloss.NewStyle().
				Foreground(clrGreen)

	statusStreamStyle = lipgloss.NewStyle().
				Foreground(clrYellow)

	toastStyle = lipgloss.NewStyle().
			Foreground(clrYellow).
			Bold(true)

	inputPromptStyle = lipgloss.NewStyle().
				Foreground(clrPurple)
)
