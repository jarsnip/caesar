package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// tokenState holds cumulative token counts displayed in the status bar.
type tokenState struct {
	prompt     int
	completion int
	maxTokens  int
}

func (t tokenState) total() int { return t.prompt + t.completion }

func (t tokenState) pct() float64 {
	if t.maxTokens <= 0 {
		return 0
	}
	return float64(t.total()) / float64(t.maxTokens)
}

// renderStatusBar returns the one-line status string for the bottom of the TUI.
//
// Format: agent · model · 🔎 on/off · ████▌ 12k/32k (37%) · state [toast]
func (m Model) renderStatusBar() string {
	// Agent
	agent := statusAgentStyle.Render(m.activeAgent.Name)

	// Model
	model := statusModelStyle.Render(m.activeAgent.Model)

	// Search indicator
	var searchPart string
	if m.searchEnabled {
		searchPart = statusSearchOnStyle.Render("🔎 on")
	} else {
		searchPart = statusSearchOffStyle.Render("🔎 off")
	}

	// Token bar
	tokenPart := renderTokenBar(m.tokens)

	// State
	var state string
	if m.streaming {
		state = statusStreamStyle.Render(m.spinner.View() + " thinking")
	} else {
		state = statusReadyStyle.Render("ready")
	}

	sep := lipgloss.NewStyle().Foreground(clrDim).Render(" · ")
	bar := strings.Join([]string{agent, model, searchPart, tokenPart, state}, sep)

	// Append toast if active
	if m.toastText != "" {
		bar += "   " + toastStyle.Render(m.toastText)
	}

	return bar
}

// renderTokenBar renders a 10-cell progress bar colour-coded by fill level.
//
// Green ≤50% | Yellow 51-80% | Red >80%
func renderTokenBar(t tokenState) string {
	const barWidth = 10

	pct := t.pct()
	filled := int(pct * barWidth)
	if filled > barWidth {
		filled = barWidth
	}

	var barClr lipgloss.Color
	switch {
	case pct > 0.80:
		barClr = clrRed
	case pct > 0.50:
		barClr = clrYellow
	default:
		barClr = clrGreen
	}

	bar := lipgloss.NewStyle().Foreground(barClr).Render(
		strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled),
	)

	total := t.total()
	maxT := t.maxTokens
	if maxT <= 0 {
		maxT = 32768
	}

	suffix := fmt.Sprintf(" %dk/%dk (%.0f%%)", total/1000, maxT/1000, pct*100)
	return bar + lipgloss.NewStyle().Foreground(clrDim).Render(suffix)
}

// tokenDetail returns a multi-line breakdown for the /tokens command.
func (m Model) tokenDetail() string {
	t := m.tokens
	return fmt.Sprintf(
		"prompt: %d\ncompletion: %d\ntotal: %d\nmax: %d\nused: %.1f%%",
		t.prompt, t.completion, t.total(), t.maxTokens, t.pct()*100,
	)
}
