package search

import (
	"context"
	"errors"
)

// ErrNotImplemented is returned by provider stubs.
var ErrNotImplemented = errors.New("search provider not implemented")

// Result is a single search result returned by a provider.
type Result struct {
	Title         string `json:"title"`
	URL           string `json:"url"`
	Snippet       string `json:"snippet"`
	PublishedDate string `json:"published_date,omitempty"`
}

// Provider is the interface that search backends must satisfy.
type Provider interface {
	Search(ctx context.Context, query string, maxResults int) ([]Result, error)
}
