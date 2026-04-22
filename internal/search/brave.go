package search

import "context"

// Brave is a stub for the Brave Search API. Not implemented in v1.
type Brave struct{}

func (b *Brave) Search(_ context.Context, _ string, _ int) ([]Result, error) {
	return nil, ErrNotImplemented
}
