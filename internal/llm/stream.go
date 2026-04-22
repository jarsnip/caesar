package llm

import (
	"context"
	"errors"
	"io"

	openai "github.com/sashabaranov/go-openai"
)

// ToolCall is a tool invocation requested by the model.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// Message is a single chat message sent to or received from the LLM.
type Message struct {
	Role       string     // system | user | assistant | tool
	Content    string
	ToolCallID string     // non-empty for role=="tool"
	ToolCalls  []ToolCall // non-empty for assistant messages that requested tool calls
}

// Usage holds the token counts returned by the API for a single request.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// Event is one item emitted on the streaming channel.
// Exactly one of Delta, Usage, ToolCalls, or Err is meaningful per event.
type Event struct {
	Delta     string     // text content delta
	Usage     *Usage     // set in the final usage event before channel close
	ToolCalls []ToolCall // set when finish_reason=="tool_calls"
	Err       error      // set when the stream fails; channel closed immediately after
}

// Chat opens a streaming chat completion and returns a channel of Events.
// The channel is closed when the stream ends (EOF, error, or context cancel).
// Callers must drain the channel.
func (c *Client) Chat(ctx context.Context, model string, messages []Message, tools []openai.Tool) <-chan Event {
	ch := make(chan Event, 64)
	go func() {
		defer close(ch)
		c.runStream(ctx, model, messages, tools, ch)
	}()
	return ch
}

type pendingCall struct {
	id   string
	name string
	args string
}

func (c *Client) runStream(
	ctx context.Context,
	model string,
	msgs []Message,
	tools []openai.Tool,
	ch chan<- Event,
) {
	oaiMsgs := make([]openai.ChatCompletionMessage, len(msgs))
	for i, m := range msgs {
		oaiMsg := openai.ChatCompletionMessage{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
		}
		for _, tc := range m.ToolCalls {
			oaiMsg.ToolCalls = append(oaiMsg.ToolCalls, openai.ToolCall{
				ID:   tc.ID,
				Type: openai.ToolTypeFunction,
				Function: openai.FunctionCall{
					Name:      tc.Name,
					Arguments: tc.Arguments,
				},
			})
		}
		oaiMsgs[i] = oaiMsg
	}

	req := openai.ChatCompletionRequest{
		Model:    model,
		Messages: oaiMsgs,
		Stream:   true,
		StreamOptions: &openai.StreamOptions{
			IncludeUsage: true,
		},
	}
	if len(tools) > 0 {
		req.Tools = tools
	}

	stream, err := c.oai.CreateChatCompletionStream(ctx, req)
	if err != nil {
		ch <- Event{Err: err}
		return
	}
	defer stream.Close()

	pending := make(map[int]*pendingCall)
	var finishReason openai.FinishReason

	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			ch <- Event{Err: err}
			return
		}

		// Usage arrives in a trailing chunk with empty choices.
		if chunk.Usage != nil {
			ch <- Event{Usage: &Usage{
				PromptTokens:     chunk.Usage.PromptTokens,
				CompletionTokens: chunk.Usage.CompletionTokens,
				TotalTokens:      chunk.Usage.TotalTokens,
			}}
			continue
		}

		if len(chunk.Choices) == 0 {
			continue
		}

		choice := chunk.Choices[0]

		if choice.FinishReason != "" {
			finishReason = choice.FinishReason
		}

		// Accumulate tool call deltas by index.
		for _, tc := range choice.Delta.ToolCalls {
			idx := 0
			if tc.Index != nil {
				idx = *tc.Index
			}
			if _, exists := pending[idx]; !exists {
				pending[idx] = &pendingCall{}
			}
			p := pending[idx]
			if tc.ID != "" {
				p.id = tc.ID
			}
			if tc.Function.Name != "" {
				p.name = tc.Function.Name
			}
			p.args += tc.Function.Arguments
		}

		if delta := choice.Delta.Content; delta != "" {
			ch <- Event{Delta: delta}
		}
	}

	// Emit assembled tool calls after stream ends.
	if finishReason == openai.FinishReasonToolCalls && len(pending) > 0 {
		toolCalls := make([]ToolCall, 0, len(pending))
		for i := 0; i < len(pending); i++ {
			if p, ok := pending[i]; ok {
				toolCalls = append(toolCalls, ToolCall{
					ID:        p.id,
					Name:      p.name,
					Arguments: p.args,
				})
			}
		}
		if len(toolCalls) > 0 {
			ch <- Event{ToolCalls: toolCalls}
		}
	}
}
