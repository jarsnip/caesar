package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaults_NoFile(t *testing.T) {
	cfg, err := Load("/nonexistent/path/config.toml")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DefaultAgent != "research" {
		t.Errorf("DefaultAgent = %q, want %q", cfg.DefaultAgent, "research")
	}
	if cfg.Context.MaxTokens != 32768 {
		t.Errorf("Context.MaxTokens = %d, want 32768", cfg.Context.MaxTokens)
	}
	if cfg.Context.CompactThreshold != 0.80 {
		t.Errorf("Context.CompactThreshold = %f, want 0.80", cfg.Context.CompactThreshold)
	}
	if cfg.Search.Provider != "tavily" {
		t.Errorf("Search.Provider = %q, want %q", cfg.Search.Provider, "tavily")
	}
	if !cfg.Search.EnabledDefault {
		t.Error("Search.EnabledDefault = false, want true")
	}
	if cfg.Gateway.AuthHeader != "Salad-Api-Key" {
		t.Errorf("Gateway.AuthHeader = %q, want %q", cfg.Gateway.AuthHeader, "Salad-Api-Key")
	}
	if cfg.UI.OneshotAgent != "quick" {
		t.Errorf("UI.OneshotAgent = %q, want %q", cfg.UI.OneshotAgent, "quick")
	}
	if _, ok := cfg.Agents["research"]; !ok {
		t.Error("Agents[research] missing from defaults")
	}
	if _, ok := cfg.Agents["quick"]; !ok {
		t.Error("Agents[quick] missing from defaults")
	}
	if _, ok := cfg.Agents["planner"]; !ok {
		t.Error("Agents[planner] missing from defaults")
	}
}

func TestLoadFile_OverridesDefaults(t *testing.T) {
	toml := `
default_agent = "quick"

[gateway]
base_url = "https://example.salad.cloud/v1"
api_key  = "test-key"

[context]
max_tokens = 65536
`
	path := writeTempConfig(t, toml)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DefaultAgent != "quick" {
		t.Errorf("DefaultAgent = %q, want %q", cfg.DefaultAgent, "quick")
	}
	if cfg.Gateway.BaseURL != "https://example.salad.cloud/v1" {
		t.Errorf("Gateway.BaseURL = %q", cfg.Gateway.BaseURL)
	}
	if cfg.Gateway.APIKey != "test-key" {
		t.Errorf("Gateway.APIKey = %q, want %q", cfg.Gateway.APIKey, "test-key")
	}
	if cfg.Context.MaxTokens != 65536 {
		t.Errorf("Context.MaxTokens = %d, want 65536", cfg.Context.MaxTokens)
	}
	// Fields not in the file should retain defaults.
	if cfg.Context.CompactThreshold != 0.80 {
		t.Errorf("Context.CompactThreshold = %f, want 0.80", cfg.Context.CompactThreshold)
	}
}

func TestEnvVarInterpolation(t *testing.T) {
	t.Setenv("MY_API_KEY", "secret-from-env")
	toml := `
[gateway]
api_key = "${MY_API_KEY}"
`
	path := writeTempConfig(t, toml)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Gateway.APIKey != "secret-from-env" {
		t.Errorf("Gateway.APIKey = %q, want %q", cfg.Gateway.APIKey, "secret-from-env")
	}
}

func TestEnvVarInterpolation_UnsetVarKeptLiteral(t *testing.T) {
	os.Unsetenv("DEFINITELY_NOT_SET_XYZ")
	// base_url is a string field that goes through interpolation but is NOT
	// subject to the API-key env fallback path, so we can observe the raw
	// "leave it literal" behavior here.
	toml := `
[gateway]
base_url = "${DEFINITELY_NOT_SET_XYZ}"
`
	path := writeTempConfig(t, toml)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Gateway.BaseURL != "${DEFINITELY_NOT_SET_XYZ}" {
		t.Errorf("Gateway.BaseURL = %q, want literal placeholder", cfg.Gateway.BaseURL)
	}
}

func TestEnvFallback_UnresolvedPlaceholderTreatedAsEmpty(t *testing.T) {
	t.Setenv("SALAD_API_KEY", "salad-fallback")
	toml := `
[gateway]
api_key = "${SOME_UNSET_VAR}"
`
	path := writeTempConfig(t, toml)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Gateway.APIKey != "salad-fallback" {
		t.Errorf("Gateway.APIKey = %q, want %q (placeholder should fall through to SALAD_API_KEY)",
			cfg.Gateway.APIKey, "salad-fallback")
	}
}

func TestEnvFallback_SaladAPIKey(t *testing.T) {
	t.Setenv("SALAD_API_KEY", "salad-fallback")
	cfg, err := Load("/nonexistent/config.toml")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Gateway.APIKey != "salad-fallback" {
		t.Errorf("Gateway.APIKey = %q, want %q", cfg.Gateway.APIKey, "salad-fallback")
	}
}

func TestEnvFallback_TavilyAPIKey(t *testing.T) {
	t.Setenv("TAVILY_API_KEY", "tavily-fallback")
	cfg, err := Load("/nonexistent/config.toml")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Search.APIKey != "tavily-fallback" {
		t.Errorf("Search.APIKey = %q, want %q", cfg.Search.APIKey, "tavily-fallback")
	}
}

func TestEnvFallback_FileKeyTakesPrecedence(t *testing.T) {
	t.Setenv("SALAD_API_KEY", "salad-fallback")
	toml := `
[gateway]
api_key = "explicit-key"
`
	path := writeTempConfig(t, toml)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Gateway.APIKey != "explicit-key" {
		t.Errorf("Gateway.APIKey = %q, want %q", cfg.Gateway.APIKey, "explicit-key")
	}
}

func TestMarshal_RoundTrip(t *testing.T) {
	cfg := defaults()
	cfg.Gateway.BaseURL = "https://example.com/v1"
	cfg.Gateway.APIKey = "roundtrip-key"

	data, err := Marshal(cfg)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if len(data) == 0 {
		t.Fatal("Marshal() returned empty output")
	}

	path := writeTempConfig(t, string(data))
	cfg2, err := Load(path)
	if err != nil {
		t.Fatalf("Load() after Marshal error = %v", err)
	}
	if cfg2.Gateway.BaseURL != cfg.Gateway.BaseURL {
		t.Errorf("round-trip Gateway.BaseURL = %q, want %q", cfg2.Gateway.BaseURL, cfg.Gateway.BaseURL)
	}
	if cfg2.Gateway.APIKey != cfg.Gateway.APIKey {
		t.Errorf("round-trip Gateway.APIKey = %q, want %q", cfg2.Gateway.APIKey, cfg.Gateway.APIKey)
	}
}

func TestResolveConfigPath_ExplicitArg(t *testing.T) {
	os.Unsetenv("CAESAR_CONFIG")
	got := resolveConfigPath("/explicit/path.toml")
	if got != "/explicit/path.toml" {
		t.Errorf("resolveConfigPath = %q, want explicit path", got)
	}
}

func TestResolveConfigPath_EnvVar(t *testing.T) {
	t.Setenv("CAESAR_CONFIG", "/from/env.toml")
	got := resolveConfigPath("")
	if got != "/from/env.toml" {
		t.Errorf("resolveConfigPath = %q, want env var path", got)
	}
}

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("writeTempConfig: %v", err)
	}
	return path
}
