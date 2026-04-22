package search_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jarsnip/caesar/internal/search"
)

func TestTavilySearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}

		var req struct {
			Query      string `json:"query"`
			MaxResults int    `json:"max_results"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Query == "" {
			t.Error("empty query")
		}
		if req.MaxResults != 3 {
			t.Errorf("expected max_results=3, got %d", req.MaxResults)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"results": []map[string]interface{}{
				{
					"title":          "Result One",
					"url":            "https://example.com/1",
					"content":        "Snippet one",
					"published_date": "2024-01-01",
				},
				{
					"title":   "Result Two",
					"url":     "https://example.com/2",
					"content": "Snippet two",
				},
			},
		})
	}))
	defer srv.Close()

	// Patch the endpoint via a custom client by wrapping the provider.
	// Since Tavily hardcodes its URL, we test via a real provider pointed at our mock.
	// We inject via a thin wrapper that replaces the HTTP client.
	provider := search.NewTavilyWithEndpoint("dummy-key", srv.URL)

	results, err := provider.Search(context.Background(), "test query", 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if results[0].Title != "Result One" {
		t.Errorf("expected 'Result One', got %q", results[0].Title)
	}
	if results[0].URL != "https://example.com/1" {
		t.Errorf("expected URL, got %q", results[0].URL)
	}
	if results[0].Snippet != "Snippet one" {
		t.Errorf("expected snippet, got %q", results[0].Snippet)
	}
	if results[0].PublishedDate != "2024-01-01" {
		t.Errorf("expected published date, got %q", results[0].PublishedDate)
	}
}

func TestTavilySearchError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error": "invalid api key",
		})
	}))
	defer srv.Close()

	provider := search.NewTavilyWithEndpoint("bad-key", srv.URL)
	_, err := provider.Search(context.Background(), "query", 5)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
