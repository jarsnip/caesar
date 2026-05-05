# Caesar

Terminal-native AI research assistant with a TUI and one-shot CLI mode, powered by [SaladCloud](https://salad.com).

## Quickstart

```sh
brew install jarsnip/tap/caesar     # macOS / Linux
caesar --init                        # interactive setup, asks for your keys
caesar "what is a merkle tree"       # one-shot answer
caesar                                # launch the TUI
```

## Install

**Homebrew** (macOS / Linux):

```sh
brew install jarsnip/tap/caesar
```

**Pre-built binaries:** download from [Releases](https://github.com/jarsnip/caesar/releases) for macOS (arm64/amd64), Linux (arm64/amd64), and Windows (amd64).

**From source** (requires Go 1.25+):

```sh
go install github.com/jarsnip/caesar/cmd/caesar@latest
```

Or clone and build:

```sh
git clone https://github.com/jarsnip/caesar
cd caesar
make install
```

## Setup

`caesar --init` runs an interactive wizard that asks for your SaladCloud key (and optionally Tavily for web search), runs a connectivity check, and writes the config. If `$SALAD_API_KEY` / `$TAVILY_API_KEY` are already set, it offers to use those.

For CI or scripted setup, use `caesar --init --non-interactive` to write a static template and configure via env vars:

```sh
export SALAD_API_KEY=your-key
export TAVILY_API_KEY=your-key
```

Config is written to `$XDG_CONFIG_HOME/caesar/config.toml` (Linux/macOS) or `%APPDATA%\caesar\config.toml` (Windows). See [docs/CONFIG.md](docs/CONFIG.md) for all options.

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
| `-n, --no-search` | Disable web search for this query |
| `--init` | Run the interactive setup wizard (or write a static config with `--non-interactive`) |
| `--non-interactive` | With `--init`, skip the prompts and write a static template |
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
| `Ctrl+L` | Clear screen |
| `Ctrl+C` | Cancel stream (double-tap to quit) |
| `Ctrl+D` | Quit |
| `PgUp`/`PgDn` | Scroll history |

### Slash Commands

| Command | Description |
|---------|-------------|
| `/agent <name>` | Switch agent (or print current with no arg) |
| `/search on\|off\|toggle` | Toggle web search |
| `/new` | Start new session |
| `/clear` | Clear message history |
| `/tokens` | Show token usage breakdown |
| `/help` | Show help |
| `/quit` | Quit |

> Loading previous sessions, `/compact`, `/export`, and `/model` are tracked in [`BUILD_PLAN.md`](BUILD_PLAN.md) and not yet shipped.

## Agents

| Agent | Model | Best for |
|-------|-------|----------|
| `research` | qwen3.5-27b | Deep research, cited answers |
| `quick` | qwen3.5-9b | Fast facts, short questions |
| `planner` | qwen3.5-27b | Structured plans and breakdowns |

All five SaladCloud AI Gateway models — `qwen3.5-35b-a3b`, `qwen3.5-27b`, `qwen3.5-9b`, `llama-3.1-8b-instruct`, `mistral-7b-0.3-instruct` — are usable; pick any of them in `config.toml`. See [docs/AGENTS.md](docs/AGENTS.md) for details and customisation.

## Docs

- [Configuration reference](docs/CONFIG.md)
- [Agents](docs/AGENTS.md)
