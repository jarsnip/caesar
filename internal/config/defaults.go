package config

import (
	"path/filepath"
	"runtime"
)

func defaults() *Config {
	return &Config{
		DefaultAgent: "research",
		Gateway: GatewayConfig{
			BaseURL:    "https://ai.salad.cloud/v1",
			APIKey:     "${SALAD_API_KEY}",
			AuthHeader: "Authorization",
		},
		Context: ContextConfig{
			MaxTokens:        32768,
			CompactThreshold: 0.80,
			KeepLastTurns:    4,
			CompactWithModel: "qwen3.5-9b",
		},
		Storage: StorageConfig{
			Path: defaultStoragePath(),
		},
		Search: SearchConfig{
			Provider:       "tavily",
			MaxResults:     5,
			EnabledDefault: true,
		},
		Agents: map[string]AgentConfig{
			"research": {
				Model:        "qwen3.5-35b-a3b",
				Temperature:  0.3,
				MaxToolCalls: 3,
			},
			"quick": {
				Model:        "qwen3.5-9b",
				Temperature:  0.2,
				MaxToolCalls: 3,
			},
			"planner": {
				Model:        "qwen3.5-35b-a3b",
				Temperature:  0.4,
				MaxToolCalls: 3,
			},
		},
		UI: UIConfig{
			Theme:          "dark",
			RenderMarkdown: true,
			ShowTokenBar:   true,
			ShowCost:       false,
			OneshotAgent:   "quick",
		},
	}
}

func defaultStoragePath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(LocalDataDir(), "caesar", "sessions.db")
	}
	// XDG data home on Linux/macOS
	return "~/.local/share/caesar/sessions.db"
}
