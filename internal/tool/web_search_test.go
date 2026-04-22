package tool_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jarsnip/caesar/internal/search"
	"github.com/jarsnip/caesar/internal/tool"
)

type mockProvider struct {
	results []search.Result
	err     error
	called  int
	query   string
}

func (m *mockProvider) Search(_ context.Context, query string, _ int) ([]search.Result, error) {
	m.called++
	m.query = query
	return m.results, m.err
}

func TestWebSearchExecute(t *testing.T) {
	mock := &mockProvider{
		results: []search.Result{
			{Title: "UK Rate", URL: "https://boe.co.uk", Snippet: "5.25%"},
		},
	}

	wsTool := tool.NewWebSearch(mock)

	if wsTool.Name() != "web_search" {
		t.Errorf("expected name 'web_search', got %q", wsTool.Name())
	}

	result, err := wsTool.Execute(context.Background(), `{"query":"UK base rate","max_results":3}`)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if mock.called != 1 {
		t.Errorf("expected 1 search call, got %d", mock.called)
	}
	if mock.query != "UK base rate" {
		t.Errorf("expected query 'UK base rate', got %q", mock.query)
	}
	if result == "" {
		t.Error("expected non-empty result")
	}
}

func TestWebSearchExecuteError(t *testing.T) {
	mock := &mockProvider{err: errors.New("network error")}
	wsTool := tool.NewWebSearch(mock)

	_, err := wsTool.Execute(context.Background(), `{"query":"test"}`)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestWebSearchSchema(t *testing.T) {
	mock := &mockProvider{}
	wsTool := tool.NewWebSearch(mock)
	schema := wsTool.Schema()

	if schema.Function == nil {
		t.Fatal("schema Function is nil")
	}
	if schema.Function.Name != "web_search" {
		t.Errorf("expected function name 'web_search', got %q", schema.Function.Name)
	}
}

func TestSearchProviderNotImplemented(t *testing.T) {
	brave := &search.Brave{}
	_, err := brave.Search(context.Background(), "test", 5)
	if !errors.Is(err, search.ErrNotImplemented) {
		t.Errorf("expected ErrNotImplemented, got %v", err)
	}

	sng := &search.SearXNG{}
	_, err = sng.Search(context.Background(), "test", 5)
	if !errors.Is(err, search.ErrNotImplemented) {
		t.Errorf("expected ErrNotImplemented, got %v", err)
	}
}
