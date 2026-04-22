package tool

import (
	"context"

	openai "github.com/sashabaranov/go-openai"
)

// Tool is the interface for callable tools offered to the LLM.
type Tool interface {
	Name() string
	Schema() openai.Tool
	Execute(ctx context.Context, args string) (string, error)
}
