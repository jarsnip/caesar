package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/jarsnip/caesar/internal/render"
)

// entryRole constants.
const (
	roleUser      = "user"
	roleAssistant = "assistant"
	roleTool      = "tool"
	roleError     = "error"
	roleSystem    = "system" // e.g. "web search disabled" notices
)

// chatEntry is one rendered row in the conversation viewport.
type chatEntry struct {
	role     string
	content  string // raw text (accumulated during streaming for assistant)
	rendered string // glamour-rendered markdown (set on stream done for assistant)
}

// buildViewportContent joins all chat entries into a single string for the
// bubbles/viewport. Called on every delta and after stream completion.
func (m Model) buildViewportContent() string {
	var b strings.Builder

	for _, e := range m.chatEntries {
		switch e.role {
		case roleUser:
			b.WriteString(renderUserEntry(e.content, m.viewport.Width))
		case roleAssistant:
			b.WriteString(renderAssistantEntry(e, m.viewport.Width, m.cfg.UI.Theme))
		case roleTool:
			b.WriteString(toolRowStyle.Render("🔎 "+e.content) + "\n\n")
		case roleError:
			b.WriteString(errorBoxStyle.Render(e.content) + "\n\n")
		case roleSystem:
			b.WriteString(lipgloss.NewStyle().Foreground(clrDim).Italic(true).Render(e.content) + "\n\n")
		}
	}

	return b.String()
}

func renderUserEntry(content string, viewWidth int) string {
	label := userLabelStyle.Render("you") + ":"
	labelW := lipgloss.Width(label) + 1 // +1 for space

	contentW := viewWidth - labelW
	if contentW < 20 {
		contentW = viewWidth
		// Label on its own line
		return label + "\n" +
			lipgloss.NewStyle().Width(contentW).Render(content) + "\n\n"
	}

	wrapped := lipgloss.NewStyle().Width(contentW).Render(content)
	lines := strings.Split(strings.TrimRight(wrapped, "\n"), "\n")

	var sb strings.Builder
	indent := strings.Repeat(" ", labelW)
	for i, line := range lines {
		if i == 0 {
			sb.WriteString(label + " " + line + "\n")
		} else {
			sb.WriteString(indent + line + "\n")
		}
	}
	sb.WriteString("\n")
	return sb.String()
}

func renderAssistantEntry(e chatEntry, viewWidth int, theme string) string {
	label := assistantLabelStyle.Render("assistant") + ":\n"
	switch {
	case e.rendered != "":
		return label + e.rendered
	case e.content != "":
		// Still streaming — show raw text; Glamour renders on completion.
		return label + e.content + "\n\n"
	default:
		return label + "\n"
	}
}

// renderFinalAssistant renders the completed markdown for an assistant entry.
func renderFinalAssistant(e *chatEntry, viewWidth int, theme string) {
	if e.content == "" {
		return
	}
	e.rendered = render.Markdown(e.content, viewWidth, theme)
	// Fallback if glamour fails or returns nothing.
	if strings.TrimSpace(e.rendered) == "" {
		e.rendered = fmt.Sprintf("%s\n\n", e.content)
	}
}
