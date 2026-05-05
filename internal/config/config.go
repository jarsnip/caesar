package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Config is the top-level resolved configuration.
type Config struct {
	DefaultAgent string                 `toml:"default_agent"`
	Gateway      GatewayConfig          `toml:"gateway"`
	Context      ContextConfig          `toml:"context"`
	Storage      StorageConfig          `toml:"storage"`
	Search       SearchConfig           `toml:"search"`
	Agents       map[string]AgentConfig `toml:"agents"`
	UI           UIConfig               `toml:"ui"`
}

type GatewayConfig struct {
	BaseURL    string `toml:"base_url"`
	APIKey     string `toml:"api_key"`
	AuthHeader string `toml:"auth_header"`
}

type ContextConfig struct {
	MaxTokens        int     `toml:"max_tokens"`
	CompactThreshold float64 `toml:"compact_threshold"`
	KeepLastTurns    int     `toml:"keep_last_turns"`
	CompactWithModel string  `toml:"compact_with_model"`
}

type StorageConfig struct {
	Path string `toml:"path"`
}

type SearchConfig struct {
	Provider       string `toml:"provider"`
	APIKey         string `toml:"api_key"`
	MaxResults     int    `toml:"max_results"`
	EnabledDefault bool   `toml:"enabled_default"`
}

type AgentConfig struct {
	Model        string  `toml:"model"`
	Temperature  float64 `toml:"temperature"`
	SystemPrompt string  `toml:"system_prompt,omitempty"`
	MaxToolCalls int     `toml:"max_tool_calls"`
}

type UIConfig struct {
	Theme          string `toml:"theme"`
	RenderMarkdown bool   `toml:"render_markdown"`
	ShowTokenBar   bool   `toml:"show_token_bar"`
	ShowCost       bool   `toml:"show_cost"`
	OneshotAgent   string `toml:"oneshot_agent"`
}

var envVarRe = regexp.MustCompile(`\$\{([^}]+)\}`)

// Load resolves config in order: defaults → file → env var fallbacks.
// configPath may be empty, in which case the XDG/APPDATA path is used.
// Env var interpolation (${FOO}) is applied to all string fields after loading.
func Load(configPath string) (*Config, error) {
	cfg := defaults()

	path := resolveConfigPath(configPath)

	if _, err := os.Stat(path); err == nil {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
		if err := toml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	}

	interpolateStrings(cfg)
	applyEnvFallbacks(cfg)

	return cfg, nil
}

// Marshal encodes the config back to TOML bytes.
func Marshal(cfg *Config) ([]byte, error) {
	return toml.Marshal(cfg)
}

// resolveConfigPath returns the config file path to use.
// Priority: explicit arg > CAESAR_CONFIG env > XDG/APPDATA default.
func resolveConfigPath(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if v := os.Getenv("CAESAR_CONFIG"); v != "" {
		return v
	}
	return defaultConfigPath()
}

func defaultConfigPath() string {
	return filepath.Join(ConfigDir(), "caesar", "config.toml")
}

// DefaultConfigFilePath returns the platform default config file path.
// Exported so callers (e.g. --init) can display or create it.
func DefaultConfigFilePath() string { return defaultConfigPath() }

// ConfigDir returns the platform-appropriate config directory.
// Windows: %APPDATA% (AppData\Roaming)
// Linux/macOS: $XDG_CONFIG_HOME or ~/.config
func ConfigDir() string {
	if runtime.GOOS == "windows" {
		if base := os.Getenv("APPDATA"); base != "" {
			return base
		}
		return filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
	}
	if base := os.Getenv("XDG_CONFIG_HOME"); base != "" {
		return base
	}
	return filepath.Join(os.Getenv("HOME"), ".config")
}

// LocalDataDir returns the platform-appropriate local (non-roaming) data directory.
// Used for storage (sessions DB), not config.
// Windows: %LOCALAPPDATA% (AppData\Local)
// Linux/macOS: $XDG_DATA_HOME or ~/.local/share
func LocalDataDir() string {
	if runtime.GOOS == "windows" {
		if base := os.Getenv("LOCALAPPDATA"); base != "" {
			return base
		}
		return filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
	}
	if base := os.Getenv("XDG_DATA_HOME"); base != "" {
		return base
	}
	return filepath.Join(os.Getenv("HOME"), ".local", "share")
}

// interpolateStrings replaces ${VAR} patterns in all string fields with
// the corresponding environment variable value.
func interpolateStrings(cfg *Config) {
	cfg.DefaultAgent = expand(cfg.DefaultAgent)
	cfg.Gateway.BaseURL = expand(cfg.Gateway.BaseURL)
	cfg.Gateway.APIKey = expand(cfg.Gateway.APIKey)
	cfg.Gateway.AuthHeader = expand(cfg.Gateway.AuthHeader)
	cfg.Context.CompactWithModel = expand(cfg.Context.CompactWithModel)
	cfg.Storage.Path = expand(cfg.Storage.Path)
	cfg.Search.Provider = expand(cfg.Search.Provider)
	cfg.Search.APIKey = expand(cfg.Search.APIKey)
	cfg.UI.Theme = expand(cfg.UI.Theme)
	cfg.UI.OneshotAgent = expand(cfg.UI.OneshotAgent)

	for name, a := range cfg.Agents {
		a.Model = expand(a.Model)
		a.SystemPrompt = expand(a.SystemPrompt)
		cfg.Agents[name] = a
	}
}

func expand(s string) string {
	return envVarRe.ReplaceAllStringFunc(s, func(m string) string {
		key := m[2 : len(m)-1]
		if val, ok := os.LookupEnv(key); ok {
			return val
		}
		return m // leave unexpanded if var is unset
	})
}

// applyEnvFallbacks fills in API keys from well-known env vars when the
// config file left them empty. An unresolved ${VAR} placeholder (the env
// var was not set during interpolation) is also treated as empty.
func applyEnvFallbacks(cfg *Config) {
	if isUnresolvedPlaceholder(cfg.Gateway.APIKey) {
		cfg.Gateway.APIKey = ""
	}
	if cfg.Gateway.APIKey == "" {
		cfg.Gateway.APIKey = os.Getenv("SALAD_API_KEY")
	}
	if isUnresolvedPlaceholder(cfg.Search.APIKey) {
		cfg.Search.APIKey = ""
	}
	if cfg.Search.APIKey == "" {
		cfg.Search.APIKey = os.Getenv("TAVILY_API_KEY")
	}
}

func isUnresolvedPlaceholder(s string) bool {
	return strings.HasPrefix(s, "${") && strings.HasSuffix(s, "}")
}
