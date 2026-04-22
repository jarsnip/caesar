package tool

import (
	"context"
	"encoding/json"
	"fmt"

	openai "github.com/sashabaranov/go-openai"

	"github.com/jarsnip/caesar/internal/search"
)

// WebSearch is a Tool that delegates to a search.Provider.
type WebSearch struct {
	provider search.Provider
}

// NewWebSearch creates a WebSearch tool backed by the given provider.
func NewWebSearch(provider search.Provider) *WebSearch {
	return &WebSearch{provider: provider}
}

func (w *WebSearch) Name() string { return "web_search" }

func (w *WebSearch) Schema() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "web_search",
			Description: "Search the web for up-to-date information. Use for current events, recent releases, prices, specific people or products, or anything that might have changed since training.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {
						"type": "string",
						"description": "Short keyword query, 3-6 words. No quotes or operators."
					},
					"max_results": {
						"type": "integer",
						"description": "Max results to return, 1-10. Default 5."
					}
				},
				"required": ["query"]
			}`),
		},
	}
}

type webSearchArgs struct {
	Query      string `json:"query"`
	MaxResults int    `json:"max_results"`
}

func (w *WebSearch) Execute(ctx context.Context, args string) (string, error) {
	var a webSearchArgs
	if err := json.Unmarshal([]byte(args), &a); err != nil {
		return "", fmt.Errorf("parse args: %w", err)
	}
	if a.MaxResults <= 0 {
		a.MaxResults = 5
	}

	results, err := w.provider.Search(ctx, a.Query, a.MaxResults)
	if err != nil {
		return "", err
	}

	out, err := json.Marshal(results)
	if err != nil {
		return "", fmt.Errorf("marshal results: %w", err)
	}
	return string(out), nil
}
