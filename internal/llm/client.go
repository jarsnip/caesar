package llm

import (
	"net/http"
	"strings"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

// Client wraps go-openai with support for configurable auth headers.
// Salad AI Gateway uses "Authorization: Bearer <key>".
type Client struct {
	oai *openai.Client
}

// New creates a Client from explicit connection parameters.
// authHeader controls which HTTP header carries the key.
// When authHeader is "Authorization", the value is sent as "Bearer <apiKey>".
// For any other header name the value is sent as-is (no Bearer prefix).
func New(baseURL, authHeader, apiKey string) *Client {
	httpClient := &http.Client{
		Transport: &authTransport{
			inner:      defaultTransport(),
			headerName: authHeader,
			apiKey:     apiKey,
		},
		// No Timeout: streams must run indefinitely; cancellation is via context.
	}

	cfg := openai.DefaultConfig("unused") // real auth handled by transport
	cfg.BaseURL = baseURL
	cfg.HTTPClient = httpClient

	return &Client{oai: openai.NewClientWithConfig(cfg)}
}

// authTransport rewrites the auth header on every request.
// go-openai always injects "Authorization: Bearer unused"; we replace it with
// the configured header and value before the request hits the wire.
type authTransport struct {
	inner      http.RoundTripper
	headerName string
	apiKey     string
}

func (t *authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Del("Authorization")
	if strings.EqualFold(t.headerName, "Authorization") {
		req.Header.Set("Authorization", "Bearer "+t.apiKey)
	} else {
		req.Header.Set(t.headerName, t.apiKey)
	}
	return t.inner.RoundTrip(req)
}

func defaultTransport() http.RoundTripper {
	return &http.Transport{
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConns:          10,
		// No ResponseHeaderTimeout: streaming responses have long idle periods.
	}
}
