# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Caesar is a terminal-native AI research assistant: a Bubble Tea TUI plus a one-shot CLI mode (`caesar "prompt"`). The only supported LLM backend is the SaladCloud AI Gateway; other OpenAI-compatible endpoints work by accident. There are no coding-agent features (no file edits, shell exec, LSP) — see `BUILD_PLAN.md` for the full scope rationale.

## Common commands

```sh
make build           # → ./caesar (with -X main.version from git describe)
make install         # go install into $GOBIN
make run             # go run ./cmd/caesar
make test            # go test ./...
make lint            # golangci-lint run ./...
make tidy
```

Run a single test: `go test ./internal/session -run TestStore_AppendMessage -v`.

`go.mod` declares Go 1.25.0; the GitHub Actions CI in `.github/workflows/ci.yml` still pins Go 1.23 — bump both together if upgrading. Lint config is in `.golangci.yml` (v2 format, explicit allowlist of linters).

## Runtime setup

The binary needs two API keys, normally via environment:

```sh
export SALAD_API_KEY=...     # gateway.api_key fallback
export TAVILY_API_KEY=...    # search.api_key fallback
caesar --init                # scaffold config.toml at the default path
```

`caesar --print-config` dumps the fully resolved config; `caesar --ping` smoke-tests the gateway; `caesar --search-test "query"` exercises the search provider.

## Architecture

### Entry point and one-shot loop (`cmd/caesar/main.go`)
Cobra root command. With no positional args it launches the TUI; with args it runs `runOneShot`, which is the canonical example of the agent loop:

1. Resolve agent from `--agent` → `cfg.UI.OneshotAgent` → `cfg.DefaultAgent`.
2. Open the SQLite session store, create a session, persist the user message.
3. Build an `llm.Client` and (optionally) a `tool.WebSearch`.
4. Loop up to `agent.MaxToolCalls` times: stream `client.Chat`, execute any `tool_calls` the model emitted, append `role=tool` messages, stream again. When the budget is exhausted, the next turn is sent **with `tools=nil`** to force a final answer.
5. Persist the assistant reply and aggregate token usage.

The TUI in `internal/tui` reproduces the same loop inside a Bubble Tea `Model` (`tui.go` → `streamEventMsg`).

### LLM client (`internal/llm`)
`Client` wraps `github.com/sashabaranov/go-openai`. The non-obvious piece is `authTransport` (`client.go`): go-openai always injects `Authorization: Bearer unused`, so the transport strips it and writes the configured header. When `gateway.auth_header == "Authorization"` the value is sent as `Bearer <key>`; otherwise (e.g. Salad's `Salad-Api-Key`) the raw key is sent. Don't add an HTTP client `Timeout` — streaming responses idle for long stretches; cancellation is via `ctx`.

`stream.go` accumulates streamed `tool_calls` deltas by index into `pendingCall` and emits them as a single `Event{ToolCalls: ...}` when `finish_reason == "tool_calls"`. `Usage` arrives in a trailing chunk with empty `Choices`.

### Agents (`internal/agent`)
`builtins` defines the three shipped agents (`research`, `quick`, `planner`) with hard-coded models and system prompts (`prompts.go`). `NewRegistry` merges built-ins with `cfg.Agents` overrides — only non-zero fields override. Custom agents declared only in config are also registered. To add a new built-in agent, add it to `builtins` and document it in `docs/AGENTS.md` and the README.

### Tools and search (`internal/tool`, `internal/search`)
`tool.Tool` is a tiny interface (`Name`, `Schema`, `Execute`). The only implementation is `web_search`, which delegates to a `search.Provider`. Providers implement `Search(ctx, query, max) ([]Result, error)`; `tavily.go` is the only fully-implemented provider (Brave and SearxNG are stubs). The provider switch lives in `runOneShot` and the TUI — when adding a provider, update both call sites.

### Sessions (`internal/session`)
SQLite via `modernc.org/sqlite` (pure Go, no cgo). `Open` runs `migrations/001_init.sql` (embedded with `go:embed`), opens the DB with `journal_mode=WAL` and `foreign_keys=1`, and pins `MaxOpenConns=1` (single writer; WAL handles readers). IDs are ULIDs. Schema: `sessions`, `messages`, `summaries` (the `summaries` table backs context compaction; `compact.go` is currently a stub).

### Config (`internal/config`)
Resolution order in `Load`: `defaults()` → TOML file → `${VAR}` interpolation in string fields → env-var fallbacks for empty `Gateway.APIKey` (`SALAD_API_KEY`) and `Search.APIKey` (`TAVILY_API_KEY`). Path priority: explicit `--config` > `$CAESAR_CONFIG` > platform default (next to the executable, per `defaultConfigPath`). `LocalDataDir()` returns the data dir for the SQLite file (separate from config dir): `$XDG_DATA_HOME` / `~/.local/share` on Unix, `%LOCALAPPDATA%` on Windows.

### TUI (`internal/tui`)
Standard Bubble Tea Elm architecture. `Model` owns the streaming channel and a `streamCancel` for Ctrl+C. Markdown rendering goes through `internal/render`, which caches Glamour `TermRenderer` instances by `(width, theme)` — width changes invalidate the cache implicitly via the key. Slash commands and keybindings are wired in `commands.go` / `keys.go`; the README has the full list.

## Conventions

- `internal/` packages are not importable externally; keep public types minimal.
- Tests live next to the code (`*_test.go`). The `errcheck` linter is disabled in test files (see `.golangci.yml`).
- `BUILD_PLAN.md` is the historical design doc, not a spec — when it disagrees with the code, the code wins.
