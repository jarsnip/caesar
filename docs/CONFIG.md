# Configuration

## File location

| Platform | Path |
|----------|------|
| Linux / macOS | `$XDG_CONFIG_HOME/caesar/config.toml` (defaults to `~/.config/caesar/config.toml`) |
| Windows | `%APPDATA%\caesar\config.toml` |

Override with `--config <path>` or the `CAESAR_CONFIG` environment variable.

Run `caesar --init` for the interactive setup wizard — it prompts for your SaladCloud / Tavily keys, runs a connectivity check, and writes the file. Add `--non-interactive` (or run with stdin redirected) to skip the prompts and write a static template instead.

Run `caesar --print-config` to see the fully resolved config.

## Environment variables

Any config value can reference an env var with `${VAR_NAME}`:

```toml
[gateway]
api_key = '${SALAD_API_KEY}'

[search]
api_key = '${TAVILY_API_KEY}'
```

## Full reference

```toml
# Default agent for the TUI. One of: research, quick, planner
default_agent = 'research'

[gateway]
# SaladCloud AI Gateway endpoint
base_url    = 'https://ai.salad.cloud/v1'
api_key     = '${SALAD_API_KEY}'
# HTTP header used to pass the key. Use 'Salad-Api-Key' for SaladCloud,
# 'Authorization' for OpenAI-compatible endpoints.
auth_header = 'Salad-Api-Key'

[context]
# Model context window size in tokens
max_tokens         = 32768
# Auto-compact when context usage reaches this fraction (0.0–1.0)
compact_threshold  = 0.8
# Turns to keep verbatim after compaction
keep_last_turns    = 4
# Model used to produce the compaction summary
compact_with_model = 'qwen3.5-9b'

[storage]
# SQLite database path. Defaults to the OS data directory.
# Linux/macOS: $XDG_DATA_HOME/caesar/sessions.db
# Windows:     %LOCALAPPDATA%\caesar\sessions.db
path = ''

[search]
# Search provider. Supported: tavily
provider        = 'tavily'
api_key         = '${TAVILY_API_KEY}'
max_results     = 5
# Whether web search is on by default in the TUI and one-shot mode
enabled_default = true

[ui]
# Color theme: dark, light, auto
theme           = 'dark'
# Render markdown in the TUI
render_markdown = true
# Show token usage bar
show_token_bar  = true
# Show estimated cost per message
show_cost       = false
# Agent used for `caesar <prompt>` one-shot mode
oneshot_agent   = 'quick'

# Per-agent overrides — all fields optional
[agents.research]
model          = 'qwen3.5-27b'
temperature    = 0.3
max_tool_calls = 3
# system_prompt = 'Custom system prompt...'

[agents.quick]
model          = 'qwen3.5-9b'
temperature    = 0.2
max_tool_calls = 3

[agents.planner]
model          = 'qwen3.5-27b'
temperature    = 0.4
max_tool_calls = 3
```
