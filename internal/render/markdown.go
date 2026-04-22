package render

import (
	"fmt"
	"sync"

	"github.com/charmbracelet/glamour"
)

var (
	mu        sync.Mutex
	renderers = map[string]*glamour.TermRenderer{}
)

// Markdown renders markdown content using Glamour.
// Results are cached by (width, theme) for efficiency.
func Markdown(content string, width int, theme string) string {
	if content == "" {
		return ""
	}

	key := fmt.Sprintf("%d_%s", width, theme)

	mu.Lock()
	r, ok := renderers[key]
	if !ok {
		style := "dark"
		if theme == "light" {
			style = "light"
		}
		wrapWidth := width - 4
		if wrapWidth < 20 {
			wrapWidth = 20
		}
		var err error
		r, err = glamour.NewTermRenderer(
			glamour.WithStandardStyle(style),
			glamour.WithWordWrap(wrapWidth),
		)
		if err != nil {
			mu.Unlock()
			return content
		}
		renderers[key] = r
	}
	mu.Unlock()

	out, err := r.Render(content)
	if err != nil {
		return content
	}
	return out
}
