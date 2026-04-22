package tui

import (
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/lipgloss"
)

const inputHeight = 3 // visible lines in the textarea

// newTextarea creates and configures the input textarea.
func newTextarea() textarea.Model {
	ta := textarea.New()
	ta.Placeholder = "ask something or /command"
	ta.ShowLineNumbers = false
	ta.SetHeight(inputHeight)
	ta.Focus()

	// Remove default border so we control the visual separation ourselves.
	noBase := lipgloss.NewStyle()
	ta.FocusedStyle.Base = noBase
	ta.BlurredStyle.Base = noBase

	// Prompt for each line.
	ta.Prompt = inputPromptStyle.Render("> ")

	// Override InsertNewline so plain Enter is not consumed by the textarea.
	// Our Update loop intercepts Enter and calls handleSend instead.
	// Shift+Enter (where supported) inserts a real newline.
	ta.KeyMap.InsertNewline = key.NewBinding(
		key.WithKeys("shift+enter", "ctrl+j"),
		key.WithHelp("shift+enter", "newline"),
	)

	return ta
}
