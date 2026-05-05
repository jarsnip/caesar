package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	openai "github.com/sashabaranov/go-openai"

	"github.com/jarsnip/caesar/internal/agent"
	"github.com/jarsnip/caesar/internal/config"
	"github.com/jarsnip/caesar/internal/llm"
	"github.com/jarsnip/caesar/internal/search"
	"github.com/jarsnip/caesar/internal/session"
	"github.com/jarsnip/caesar/internal/tool"
)

// ─── Bubble Tea message types ─────────────────────────────────────────────────

// streamEventMsg is emitted by the goroutine driving a conversation turn.
// Exactly one meaningful field is set per message.
type streamEventMsg struct {
	delta     string    // text chunk from the LLM
	toolQuery string    // non-empty: model called web_search with this query
	usage     *llm.Usage
	err       error
	done      bool // stream finished (check err for reason)
}

// toastExpiredMsg clears the transient status toast.
type toastExpiredMsg struct{}

// ─── Model ────────────────────────────────────────────────────────────────────

// Model is the root Bubble Tea model for the Caesar TUI.
type Model struct {
	// infrastructure
	cfg      *config.Config
	store    *session.Store
	registry *agent.Registry
	client   *llm.Client
	wsTool   *tool.WebSearch // nil when search is not configured

	// session state
	sess          *session.Session
	llmMessages   []llm.Message // user/assistant/tool (no system prompt; prepended per turn)
	chatEntries   []chatEntry   // rendered chat rows
	activeAgent   *agent.Agent
	searchEnabled bool
	tokens        tokenState

	// UI widgets
	viewport viewport.Model
	textarea textarea.Model
	spinner  spinner.Model

	// layout
	width, height int
	ready         bool

	// streaming
	streaming         bool
	streamCh          <-chan streamEventMsg
	streamCancel      context.CancelFunc
	streamingEntryIdx int // index in chatEntries of the in-progress assistant entry (-1 = none)

	// Ctrl+C double-press tracking
	ctrlCCount int
	lastCtrlC  time.Time

	// toast
	toastText string
}

// ─── Constructor & Run ────────────────────────────────────────────────────────

// Run builds the model and hands control to Bubble Tea.
func Run(cfg *config.Config) error {
	if cfg.Gateway.BaseURL == "" {
		return fmt.Errorf("gateway.base_url is not set — run 'caesar --init' to scaffold a config")
	}
	if cfg.Gateway.APIKey == "" {
		return fmt.Errorf("gateway.api_key / SALAD_API_KEY is not set — run 'caesar --init' or 'export SALAD_API_KEY=...'")
	}

	m, err := newModel(cfg)
	if err != nil {
		return err
	}
	p := tea.NewProgram(m,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	_, err = p.Run()
	return err
}

func newModel(cfg *config.Config) (Model, error) {
	store, err := session.Open(cfg.Storage.Path)
	if err != nil {
		return Model{}, fmt.Errorf("open session store: %w", err)
	}

	registry := agent.NewRegistry(cfg)

	agentName := cfg.DefaultAgent
	if agentName == "" {
		agentName = "quick"
	}
	ag, ok := registry.Get(agentName)
	if !ok {
		ag, _ = registry.Get("quick")
		if ag == nil {
			return Model{}, fmt.Errorf("no agents registered")
		}
	}

	client := llm.New(cfg.Gateway.BaseURL, cfg.Gateway.AuthHeader, cfg.Gateway.APIKey)

	var wsTool *tool.WebSearch
	if cfg.Search.APIKey != "" {
		var provider search.Provider
		switch cfg.Search.Provider {
		case "tavily", "":
			provider = search.NewTavily(cfg.Search.APIKey)
		}
		if provider != nil {
			wsTool = tool.NewWebSearch(provider)
		}
	}

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(clrYellow)

	maxT := cfg.Context.MaxTokens
	if maxT <= 0 {
		maxT = 32768
	}

	return Model{
		cfg:               cfg,
		store:             store,
		registry:          registry,
		client:            client,
		wsTool:            wsTool,
		activeAgent:       ag,
		searchEnabled:     cfg.Search.EnabledDefault,
		tokens:            tokenState{maxTokens: maxT},
		textarea:          newTextarea(),
		spinner:           sp,
		streamingEntryIdx: -1,
	}, nil
}

// ─── Init ─────────────────────────────────────────────────────────────────────

func (m Model) Init() tea.Cmd {
	return textarea.Blink
}

// ─── Update ───────────────────────────────────────────────────────────────────

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {

	// ── Window resize ──────────────────────────────────────────────────────
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m = m.applySize()

	// ── Keyboard ───────────────────────────────────────────────────────────
	case tea.KeyMsg:
		switch msg.String() {

		case keyCtrlD:
			if m.streaming && m.streamCancel != nil {
				m.streamCancel()
			}
			return m, tea.Quit

		case keyCtrlC:
			if m.streaming && m.streamCancel != nil {
				m.streamCancel()
				m.streaming = false
				m.ctrlCCount = 0
				return m, nil
			}
			// Double-press to quit.
			if time.Since(m.lastCtrlC) < 2*time.Second {
				return m, tea.Quit
			}
			m.ctrlCCount++
			m.lastCtrlC = time.Now()
			m.toastText = "press ctrl+c again to quit"
			return m, toastAfter(2 * time.Second)

		case keyCtrlW:
			// Toggle web search (intentionally overrides terminal word-delete).
			m.searchEnabled = !m.searchEnabled
			if m.searchEnabled {
				m.toastText = "web search enabled · next prompt will search"
			} else {
				m.toastText = "web search disabled · next prompt will not search"
			}
			return m, toastAfter(2 * time.Second)

		case keyTab:
			// Always cycle agent (matches opencode behaviour).
			m.cycleAgent()
			return m, nil

		case keyCtrlL:
			m.chatEntries = nil
			m.streamingEntryIdx = -1
			m.rebuildViewport()
			return m, nil

		case keyCtrlN:
			nm, cmd := m.startNewSession()
			return nm, cmd

		case keyPgUp:
			m.viewport.HalfViewUp()
			return m, nil

		case keyPgDown:
			m.viewport.HalfViewDown()
			return m, nil

		case keyEnter:
			// Intercept Enter — send the message rather than inserting a newline.
			return m.handleSend()

		default:
			// Pass all other keys to the textarea (including shift+enter for newline).
			if !m.streaming {
				m.ctrlCCount = 0
			}
			var taCmd tea.Cmd
			m.textarea, taCmd = m.textarea.Update(msg)
			cmds = append(cmds, taCmd)
		}

	// ── Spinner tick ───────────────────────────────────────────────────────
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if m.streaming {
			cmds = append(cmds, cmd)
		}

	// ── Stream events ──────────────────────────────────────────────────────
	case streamEventMsg:
		return m.handleStreamEvent(msg)

	// ── Toast expiry ───────────────────────────────────────────────────────
	case toastExpiredMsg:
		m.toastText = ""
	}

	return m, tea.Batch(cmds...)
}

// ─── View ─────────────────────────────────────────────────────────────────────

func (m Model) View() string {
	if !m.ready {
		return "  starting caesar…\n"
	}

	divider := dividerStyle.Render(strings.Repeat("─", m.width))

	sections := []string{
		m.renderHeader(),
		divider,
		m.viewport.View(),
		divider,
		m.textarea.View(),
		divider,
		m.renderStatusBar(),
	}

	return strings.Join(sections, "\n")
}

// ─── Layout helpers ───────────────────────────────────────────────────────────

// fixedLineCount is the number of non-viewport lines in View().
// header(1) + divider(1) + divider(1) + textarea(3) + divider(1) + status(1) = 8
const fixedLines = 8

func (m Model) applySize() Model {
	vpH := m.height - fixedLines - inputHeight
	if vpH < 1 {
		vpH = 1
	}
	if !m.ready {
		m.viewport = viewport.New(m.width, vpH)
		m.ready = true
	} else {
		m.viewport.Width = m.width
		m.viewport.Height = vpH
	}
	m.textarea.SetWidth(m.width)
	m.rebuildViewport()
	return m
}

func (m *Model) rebuildViewport() {
	m.viewport.SetContent(m.buildViewportContent())
}

// ─── Header ───────────────────────────────────────────────────────────────────

func (m Model) renderHeader() string {
	title := "new session"
	if m.sess != nil {
		title = m.sess.Title
	}
	return headerStyle.Render(fmt.Sprintf("Caesar · %s · agent: %s", title, m.activeAgent.Name))
}

// ─── Send message ─────────────────────────────────────────────────────────────

func (m Model) handleSend() (tea.Model, tea.Cmd) {
	if m.streaming {
		return m, nil
	}

	input := strings.TrimSpace(m.textarea.Value())
	if input == "" {
		return m, nil
	}
	m.textarea.Reset()
	m.ctrlCCount = 0

	// Slash command?
	if strings.HasPrefix(input, "/") {
		return m.handleSlashCommand(input)
	}

	// Create session lazily on first real message.
	if m.sess == nil {
		title := truncate(input, 50)
		sess, err := m.store.Create(context.Background(), title, m.activeAgent.Name, m.activeAgent.Model)
		if err == nil {
			m.sess = sess
		}
	}

	// Persist user message.
	if m.sess != nil {
		go m.store.AppendMessage(context.Background(), &session.Message{ //nolint:errcheck
			SessionID: m.sess.ID,
			Role:      "user",
			Content:   input,
		})
	}

	// Add to in-memory LLM context and chat display.
	m.llmMessages = append(m.llmMessages, llm.Message{Role: "user", Content: input})
	m.chatEntries = append(m.chatEntries, chatEntry{role: roleUser, content: input})
	m.streamingEntryIdx = -1

	m.rebuildViewport()
	m.viewport.GotoBottom()

	// Build the message slice for this turn (fresh system prompt + history).
	msgs := make([]llm.Message, 0, len(m.llmMessages)+1)
	msgs = append(msgs, llm.Message{Role: "system", Content: m.activeAgent.SystemPrompt})
	msgs = append(msgs, m.llmMessages...)

	// Build tool list.
	var oaiTools []openai.Tool
	if m.searchEnabled && m.wsTool != nil {
		oaiTools = []openai.Tool{m.wsTool.Schema()}
	}

	// Start the conversation goroutine.
	evCh := make(chan streamEventMsg, 64)
	ctx, cancel := context.WithCancel(context.Background())
	m.streamCancel = cancel
	m.streamCh = evCh
	m.streaming = true

	maxIter := m.activeAgent.MaxToolCalls
	if maxIter <= 0 {
		maxIter = 3
	}

	go runConversationTurn(ctx, m.client, m.activeAgent.Model, msgs, oaiTools, m.wsTool, maxIter, evCh)

	return m, tea.Batch(
		waitForStream(evCh),
		m.spinner.Tick,
	)
}

// ─── Stream event handler ─────────────────────────────────────────────────────

func (m Model) handleStreamEvent(msg streamEventMsg) (tea.Model, tea.Cmd) {
	// Error (non-cancellation).
	if msg.err != nil && !errors.Is(msg.err, context.Canceled) {
		m.chatEntries = append(m.chatEntries, chatEntry{
			role:    roleError,
			content: "stream error: " + msg.err.Error(),
		})
		m.streaming = false
		m.streamingEntryIdx = -1
		m.rebuildViewport()
		m.viewport.GotoBottom()
		return m, nil
	}

	// Stream finished.
	if msg.done {
		if m.streamingEntryIdx >= 0 {
			e := &m.chatEntries[m.streamingEntryIdx]
			renderFinalAssistant(e, m.viewport.Width, m.cfg.UI.Theme)
			// Add to LLM history for next turn.
			if e.content != "" {
				m.llmMessages = append(m.llmMessages, llm.Message{
					Role:    "assistant",
					Content: e.content,
				})
				// Persist.
				if m.sess != nil {
					pt, ct := 0, 0
					if msg.usage != nil {
						pt, ct = msg.usage.PromptTokens, msg.usage.CompletionTokens
					}
					go m.store.AppendMessage(context.Background(), &session.Message{ //nolint:errcheck
						SessionID:        m.sess.ID,
						Role:             "assistant",
						Content:          e.content,
						PromptTokens:     pt,
						CompletionTokens: ct,
					})
				}
			}
		}
		if msg.usage != nil {
			m.tokens.prompt += msg.usage.PromptTokens
			m.tokens.completion += msg.usage.CompletionTokens
			if m.sess != nil {
				go m.store.AddTokens(context.Background(), m.sess.ID, //nolint:errcheck
					msg.usage.PromptTokens, msg.usage.CompletionTokens)
			}
		}
		m.streaming = false
		m.streamingEntryIdx = -1
		m.rebuildViewport()
		m.viewport.GotoBottom()
		return m, nil
	}

	// Tool call notification.
	if msg.toolQuery != "" {
		m.chatEntries = append(m.chatEntries, chatEntry{
			role:    roleTool,
			content: fmt.Sprintf(`web_search(%q)`, msg.toolQuery),
		})
		m.streamingEntryIdx = -1
		m.rebuildViewport()
		m.viewport.GotoBottom()
		return m, waitForStream(m.streamCh)
	}

	// Text delta.
	if msg.delta != "" {
		if m.streamingEntryIdx < 0 || m.chatEntries[m.streamingEntryIdx].role != roleAssistant {
			m.chatEntries = append(m.chatEntries, chatEntry{role: roleAssistant})
			m.streamingEntryIdx = len(m.chatEntries) - 1
		}
		m.chatEntries[m.streamingEntryIdx].content += msg.delta
		m.rebuildViewport()
		m.viewport.GotoBottom()
		return m, waitForStream(m.streamCh)
	}

	return m, waitForStream(m.streamCh)
}

// ─── Agent cycling ────────────────────────────────────────────────────────────

var agentOrder = []string{"research", "quick", "planner"}

func (m *Model) cycleAgent() {
	if m.streaming {
		return
	}
	cur := m.activeAgent.Name
	for i, name := range agentOrder {
		if name == cur {
			next := agentOrder[(i+1)%len(agentOrder)]
			if ag, ok := m.registry.Get(next); ok {
				m.activeAgent = ag
			}
			return
		}
	}
	// Fallback: pick first.
	if ag, ok := m.registry.Get(agentOrder[0]); ok {
		m.activeAgent = ag
	}
}

// ─── Conversation goroutine ───────────────────────────────────────────────────

// runConversationTurn runs the full LLM + tool loop in a goroutine and emits
// streamEventMsg values on ch. It closes ch when finished.
func runConversationTurn(
	ctx context.Context,
	client *llm.Client,
	model string,
	messages []llm.Message,
	oaiTools []openai.Tool,
	wsTool *tool.WebSearch,
	maxIter int,
	ch chan<- streamEventMsg,
) {
	defer close(ch)

	for toolsLeft := maxIter; ; toolsLeft-- {
		currentTools := oaiTools
		if toolsLeft <= 0 {
			currentTools = nil
		}

		eventCh := client.Chat(ctx, model, messages, currentTools)

		var (
			contentBuf strings.Builder
			toolCalls  []llm.ToolCall
			usage      *llm.Usage
		)

		for ev := range eventCh {
			if ctx.Err() != nil {
				ch <- streamEventMsg{err: ctx.Err(), done: true}
				return
			}
			if ev.Err != nil {
				ch <- streamEventMsg{err: ev.Err, done: true}
				return
			}
			if ev.Usage != nil {
				usage = ev.Usage
				continue
			}
			if ev.ToolCalls != nil {
				toolCalls = ev.ToolCalls
				continue
			}
			if ev.Delta != "" {
				contentBuf.WriteString(ev.Delta)
				select {
				case ch <- streamEventMsg{delta: ev.Delta}:
				case <-ctx.Done():
					ch <- streamEventMsg{err: ctx.Err(), done: true}
					return
				}
			}
		}

		if len(toolCalls) == 0 || toolsLeft <= 0 {
			ch <- streamEventMsg{usage: usage, done: true}
			return
		}

		// Model requested tool calls — add assistant turn then execute tools.
		messages = append(messages, llm.Message{
			Role:      "assistant",
			Content:   contentBuf.String(),
			ToolCalls: toolCalls,
		})

		for _, tc := range toolCalls {
			query := extractSearchQuery(tc.Arguments)
			select {
			case ch <- streamEventMsg{toolQuery: query}:
			case <-ctx.Done():
				ch <- streamEventMsg{err: ctx.Err(), done: true}
				return
			}

			var result string
			if wsTool != nil {
				r, err := wsTool.Execute(ctx, tc.Arguments)
				if err != nil {
					r = fmt.Sprintf("[search error: %v]", err)
				}
				result = r
			} else {
				result = "[web_search tool not available]"
			}

			messages = append(messages, llm.Message{
				Role:       "tool",
				Content:    result,
				ToolCallID: tc.ID,
			})
		}
		contentBuf.Reset()
	}
}

// ─── Commands ─────────────────────────────────────────────────────────────────

// waitForStream returns a tea.Cmd that reads the next event from ch.
func waitForStream(ch <-chan streamEventMsg) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return streamEventMsg{done: true}
		}
		return ev
	}
}

// toastAfter returns a tea.Cmd that fires toastExpiredMsg after d.
func toastAfter(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(_ time.Time) tea.Msg {
		return toastExpiredMsg{}
	})
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func extractSearchQuery(args string) string {
	var a struct {
		Query string `json:"query"`
	}
	_ = json.Unmarshal([]byte(args), &a)
	return a.Query
}
