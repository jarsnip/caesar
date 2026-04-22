package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// parseSlashCommand splits "/cmd rest..." into (cmd, rest).
func parseSlashCommand(input string) (cmd, rest string) {
	parts := strings.SplitN(strings.TrimPrefix(input, "/"), " ", 2)
	cmd = strings.ToLower(parts[0])
	if len(parts) > 1 {
		rest = strings.TrimSpace(parts[1])
	}
	return
}

// handleSlashCommand dispatches a "/" prefixed input and returns the updated
// model and any resulting command.
func (m Model) handleSlashCommand(input string) (tea.Model, tea.Cmd) {
	cmd, rest := parseSlashCommand(input)

	switch cmd {
	case "agent":
		return m.cmdAgent(rest)

	case "search":
		return m.cmdSearch(rest)

	case "tokens":
		m.appendSystem(m.tokenDetail())
		m.rebuildViewport()
		m.viewport.GotoBottom()
		return m, nil

	case "clear":
		m.chatEntries = nil
		m.llmMessages = nil
		m.streamingEntryIdx = -1
		m.rebuildViewport()
		return m, nil

	case "new":
		return m.startNewSession()

	case "help":
		m.appendSystem(helpText)
		m.rebuildViewport()
		m.viewport.GotoBottom()
		return m, nil

	case "quit", "exit":
		return m, tea.Quit

	default:
		m.appendSystem(fmt.Sprintf("unknown command /%s — type /help for a list", cmd))
		m.rebuildViewport()
		m.viewport.GotoBottom()
		return m, nil
	}
}

func (m Model) cmdAgent(name string) (tea.Model, tea.Cmd) {
	if name == "" {
		m.appendSystem(fmt.Sprintf("current agent: %s  (available: research, quick, planner)", m.activeAgent.Name))
		m.rebuildViewport()
		m.viewport.GotoBottom()
		return m, nil
	}
	ag, ok := m.registry.Get(name)
	if !ok {
		m.appendSystem(fmt.Sprintf("unknown agent %q — available: research, quick, planner", name))
		m.rebuildViewport()
		m.viewport.GotoBottom()
		return m, nil
	}
	m.activeAgent = ag
	m.appendSystem(fmt.Sprintf("switched to agent: %s", ag.Name))
	m.rebuildViewport()
	m.viewport.GotoBottom()
	return m, nil
}

func (m Model) cmdSearch(arg string) (tea.Model, tea.Cmd) {
	switch arg {
	case "on":
		m.searchEnabled = true
	case "off":
		m.searchEnabled = false
	case "toggle", "":
		m.searchEnabled = !m.searchEnabled
	}
	state := "off"
	if m.searchEnabled {
		state = "on"
	}
	m.appendSystem(fmt.Sprintf("web search: %s", state))
	m.rebuildViewport()
	m.viewport.GotoBottom()
	return m, nil
}

func (m Model) startNewSession() (tea.Model, tea.Cmd) {
	if m.streaming && m.streamCancel != nil {
		m.streamCancel()
	}
	m.chatEntries = nil
	m.llmMessages = nil
	m.streamingEntryIdx = -1
	m.sess = nil
	m.tokens = tokenState{maxTokens: m.cfg.Context.MaxTokens}
	m.rebuildViewport()
	return m, nil
}

// appendSystem adds a system-notice chat entry (used for command feedback).
func (m *Model) appendSystem(text string) {
	m.chatEntries = append(m.chatEntries, chatEntry{role: roleSystem, content: text})
}

const helpText = `Keybinds:
  Enter        send message
  Shift+Enter  newline
  Tab          cycle agent (research → quick → planner)
  Ctrl+W       toggle web search
  Ctrl+C       cancel stream / quit (press twice)
  Ctrl+D       quit
  Ctrl+L       clear screen (keeps history)
  Ctrl+N       new session
  PgUp/PgDn    scroll

Slash commands:
  /agent [name]       switch agent
  /search on|off      toggle web search
  /tokens             token usage breakdown
  /clear              clear history
  /new                new session
  /help               this message
  /quit               exit`
