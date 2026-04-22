# Caesar

Terminal-native AI research assistant with a TUI and one-shot CLI mode, powered by [SaladCloud](https://salad.com).

## Install

Requires Go 1.21+.

```sh
go install github.com/jarsnip/caesar/cmd/caesar@latest
```

Or build from source:

```sh
git clone https://github.com/jarsnip/caesar
cd caesar
make install
```

## Setup

```sh
# Scaffold config file
caesar --init

# Set API keys (or add them to your config)
export SALAD_API_KEY=your-key
export TAVILY_API_KEY=your-key
```

Config is written to `$XDG_CONFIG_HOME/caesar/config.toml` (Linux/macOS) or `%APPDATA%\caesar\config.toml` (Windows).  
See [docs/CONFIG.md](docs/CONFIG.md) for all options.

## Usage

```sh
caesar                        # Launch TUI
caesar "what is merkle tree"  # One-shot answer (streams to stdout)
caesar -a research "..."      # One-shot with specific agent
caesar --no-search "..."      # One-shot, no web search
```

### Flags

| Flag | Description |
|------|-------------|
| `-a, --agent <name>` | Agent to use: `research`, `quick`, `planner` |
| `--no-search` | Disable web search for this query |
| `--init` | Write default config to the config path |
| `--config <path>` | Override config file path |
| `--print-config` | Print resolved config as TOML |
| `--ping` | Test LLM connectivity |
| `--search-test <query>` | Debug search results |
| `-v, --version` | Print version |

## TUI

Launch with `caesar`. Type a message and press `Enter` to send.

### Keybindings

| Key | Action |
|-----|--------|
| `Tab` | Cycle agents (research → quick → planner) |
| `Ctrl+W` | Toggle web search on/off |
| `Ctrl+N` | New session |
| `Ctrl+R` | Load previous session |
| `Ctrl+K` | Command palette |
| `Ctrl+L` | Clear screen |
| `Ctrl+C` | Cancel stream (double-tap to quit) |
| `Ctrl+D` | Quit |

### Slash Commands

| Command | Description |
|---------|-------------|
| `/agent <name>` | Switch agent |
| `/model <name>` | Override model for this session |
| `/search on\|off\|toggle` | Toggle web search |
| `/new` | Start new session |
| `/load` | Load a previous session |
| `/sessions` | List sessions |
| `/clear` | Clear message history |
| `/compact` | Summarise and compress context |
| `/export [md\|json]` | Export session |
| `/tokens` | Show token usage |
| `/config` | Show current config |
| `/help` | Show help |
| `/quit` | Quit |

## Agents

| Agent | Model | Best for |
|-------|-------|----------|
| `research` | qwen3.5-35b-a3b | Deep research, cited answers |
| `quick` | qwen3.5-9b | Fast facts, short questions |
| `planner` | qwen3.5-35b-a3b | Structured plans and breakdowns |

See [docs/AGENTS.md](docs/AGENTS.md) for details and customisation.

## Docs

- [Configuration reference](docs/CONFIG.md)
- [Agents](docs/AGENTS.md)
