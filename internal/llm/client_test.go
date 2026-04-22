package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	openai "github.com/sashabaranov/go-openai"
)

// sseChunk serialises a ChatCompletionStreamResponse into an SSE "data:" line.
func sseChunk(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("sseChunk: %v", err)
	}
	return fmt.Sprintf("data: %s\n\n", b)
}

// buildChunks produces a minimal realistic SSE sequence:
// role chunk → delta chunks → stop chunk → usage chunk.
func buildChunks(model, text string, promptTokens, completionTokens int) []openai.ChatCompletionStreamResponse {
	id := "chatcmpl-test"

	role := openai.ChatCompletionStreamResponse{
		ID:    id,
		Model: model,
		Choices: []openai.ChatCompletionStreamChoice{
			{Index: 0, Delta: openai.ChatCompletionStreamChoiceDelta{Role: "assistant"}},
		},
	}

	var deltas []openai.ChatCompletionStreamResponse
	for _, word := range strings.Fields(text) {
		deltas = append(deltas, openai.ChatCompletionStreamResponse{
			ID:    id,
			Model: model,
			Choices: []openai.ChatCompletionStreamChoice{
				{Index: 0, Delta: openai.ChatCompletionStreamChoiceDelta{Content: word + " "}},
			},
		})
	}

	stop := openai.ChatCompletionStreamResponse{
		ID:    id,
		Model: model,
		Choices: []openai.ChatCompletionStreamChoice{
			{Index: 0, Delta: openai.ChatCompletionStreamChoiceDelta{}, FinishReason: "stop"},
		},
	}

	usage := openai.ChatCompletionStreamResponse{
		ID:    id,
		Model: model,
		Usage: &openai.Usage{
			PromptTokens:     promptTokens,
			CompletionTokens: completionTokens,
			TotalTokens:      promptTokens + completionTokens,
		},
	}

	chunks := []openai.ChatCompletionStreamResponse{role}
	chunks = append(chunks, deltas...)
	chunks = append(chunks, stop, usage)
	return chunks
}

func sseServer(t *testing.T, chunks []openai.ChatCompletionStreamResponse, inspect func(r *http.Request)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if inspect != nil {
			inspect(r)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		for _, chunk := range chunks {
			fmt.Fprint(w, sseChunk(t, chunk))
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}))
}

// TestChat_AuthorizationBearer verifies that when authHeader=="Authorization"
// the request carries "Authorization: Bearer <key>" — the format Salad AI
// Gateway expects.
func TestChat_AuthorizationBearer(t *testing.T) {
	const (
		wantText       = "Hello from mock"
		wantPrompt     = 12
		wantCompletion = 7
		model          = "test-model"
	)

	var gotAuth string
	chunks := buildChunks(model, wantText, wantPrompt, wantCompletion)
	srv := sseServer(t, chunks, func(r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
	})
	defer srv.Close()

	client := New(srv.URL+"/v1", "Authorization", "my-salad-key")
	ch := client.Chat(context.Background(), model, []Message{{Role: "user", Content: "hello"}}, nil)

	var got strings.Builder
	var gotUsage *Usage
	for ev := range ch {
		if ev.Err != nil {
			t.Fatalf("unexpected error: %v", ev.Err)
		}
		if ev.Usage != nil {
			gotUsage = ev.Usage
		}
		got.WriteString(ev.Delta)
	}

	if gotAuth != "Bearer my-salad-key" {
		t.Errorf("Authorization = %q, want %q", gotAuth, "Bearer my-salad-key")
	}
	if strings.TrimSpace(got.String()) != wantText {
		t.Errorf("text = %q, want %q", strings.TrimSpace(got.String()), wantText)
	}
	if gotUsage == nil {
		t.Fatal("no usage event received")
	}
	if gotUsage.PromptTokens != wantPrompt {
		t.Errorf("PromptTokens = %d, want %d", gotUsage.PromptTokens, wantPrompt)
	}
	if gotUsage.CompletionTokens != wantCompletion {
		t.Errorf("CompletionTokens = %d, want %d", gotUsage.CompletionTokens, wantCompletion)
	}
}

// TestChat_CustomHeaderNoBearerPrefix verifies that non-Authorization headers
// (e.g. "Salad-Api-Key" for self-hosted endpoints) send the value as-is with
// no "Bearer " prefix, and no Authorization header is present.
func TestChat_CustomHeaderNoBearerPrefix(t *testing.T) {
	var gotAuthorization, gotCustom string

	srv := sseServer(t, nil, func(r *http.Request) {
		gotAuthorization = r.Header.Get("Authorization")
		gotCustom = r.Header.Get("Salad-Api-Key")
	})
	defer srv.Close()

	client := New(srv.URL+"/v1", "Salad-Api-Key", "sk-saladkey")
	ch := client.Chat(context.Background(), "m", []Message{{Role: "user", Content: "hi"}}, nil)
	for range ch {
	}

	if gotAuthorization != "" {
		t.Errorf("Authorization header should be absent, got %q", gotAuthorization)
	}
	if gotCustom != "sk-saladkey" {
		t.Errorf("Salad-Api-Key = %q, want %q", gotCustom, "sk-saladkey")
	}
}

func TestChat_ContextCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	client := New(srv.URL+"/v1", "Authorization", "key")
	ch := client.Chat(ctx, "m", []Message{{Role: "user", Content: "hi"}}, nil)

	cancel()

	var gotErr error
	for ev := range ch {
		if ev.Err != nil {
			gotErr = ev.Err
		}
	}
	if gotErr == nil {
		t.Error("expected an error event after context cancellation, got none")
	}
}

func TestChat_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"unauthorized","type":"auth_error"}}`, http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := New(srv.URL+"/v1", "Authorization", "bad-key")
	ch := client.Chat(context.Background(), "m", []Message{{Role: "user", Content: "hi"}}, nil)

	var gotErr error
	for ev := range ch {
		if ev.Err != nil {
			gotErr = ev.Err
		}
	}
	if gotErr == nil {
		t.Error("expected error event for 401 response, got none")
	}
}

func TestNew_CustomAuthHeader(t *testing.T) {
	var gotHeader string

	srv := sseServer(t, nil, func(r *http.Request) {
		gotHeader = r.Header.Get("X-Custom-Auth")
	})
	defer srv.Close()

	client := New(srv.URL+"/v1", "X-Custom-Auth", "mytoken")
	ch := client.Chat(context.Background(), "m", []Message{{Role: "user", Content: "hi"}}, nil)
	for range ch {
	}

	if gotHeader != "mytoken" {
		t.Errorf("X-Custom-Auth = %q, want %q", gotHeader, "mytoken")
	}
}
