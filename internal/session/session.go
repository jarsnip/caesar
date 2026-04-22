package session

import "time"

// Session is a single conversation persisted in SQLite.
type Session struct {
	ID                   string
	Title                string
	Agent                string
	Model                string
	CreatedAt            time.Time
	UpdatedAt            time.Time
	TotalPromptTokens    int
	TotalCompletionTokens int
}

// Message is one turn in a session.
type Message struct {
	ID               string
	SessionID        string
	Role             string // system | user | assistant | tool
	Content          string
	ToolCalls        string // JSON array of tool calls; empty if none
	ToolCallID       string // non-empty for role=="tool"
	PromptTokens     int
	CompletionTokens int
	Compacted        bool
	CreatedAt        time.Time
}
