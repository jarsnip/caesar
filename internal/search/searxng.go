package search

import "context"

// SearXNG is a stub for a self-hosted SearXNG instance. Not implemented in v1.
type SearXNG struct{}

func (s *SearXNG) Search(_ context.Context, _ string, _ int) ([]Result, error) {
	return nil, ErrNotImplemented
}
