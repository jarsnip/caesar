# Caesar — Build Plan

A terminal-native research and quick-answers AI chat app. Same TUI feel as opencode, but focused on research, web search, and fast answers instead of agentic coding. Built to showcase the SaladCloud AI Gateway.

---

## 1. Scope

### In scope
- Terminal UI that matches opencode's look (Bubble Tea, same layout).
- Multi-agent system: **Research**, **Quick Answers**, **Planner**. Each agent has its own system prompt and model.
- SaladCloud AI Gateway as the only LLM provider.
- Web search tool, available to the Research agent.
- Token tracking per message and per session.
- Auto context compression when session reaches a configurable threshold.
- Session persistence in SQLite. Resume old sessions.
- Streaming responses.
- Slash commands for agent switching, model switching, compaction, export.

### Out of scope
- File editing tools, shell execution, LSP, diff view. This is not opencode. No coding-agent features.
- Multiple provider backends. Salad only. Other OpenAI-compatible endpoints will work by accident, but not advertised.
- Multi-user, web UI, cloud sync.

---

## 2. Stack

| Layer | Choice | Why |
|---|---|---|
| Language | Go 1.23+ | Matches opencode. Single static binary. Good TUI ecosystem. |
| TUI framework | [Bubble Tea](https://github.com/charmbracelet/bubbletea) | Same framework opencode uses. Elm architecture. |
| UI components | [Bubbles](https://github.com/charmbracelet/bubbles) | Textarea, viewport, spinner, progress. |
| Styling | [Lipgloss](https://github.com/charmbracelet/lipgloss) | Colours, borders, layout. |
| Markdown render | [Glamour](https://github.com/charmbracelet/glamour) | Renders assistant replies with code blocks and syntax highlight. |
| LLM client | [go-openai](https://github.com/sashabaranov/go-openai) | OpenAI-compatible. Supports custom headers (needed for `Salad-Api-Key`). |
| Tokenizer | [tiktoken-go](https://github.com/pkoukk/tiktoken-go) | Not accurate for Qwen but close enough for threshold detection. Server returns exact counts via `usage`. |
| HTTP client | `net/http` + `resty` optional | For web search calls. |
| Storage | SQLite via [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) | Pure Go, no cgo. Ships anywhere. |
| Config | TOML via [go-toml/v2](https://github.com/pelletier/go-toml) | Human-editable, well-supported. |
| CLI | [Cobra](https://github.com/spf13/cobra) | Standard for Go CLIs. |
| Logging | `log/slog` | Standard library. Log to file, not stdout (TUI owns stdout). |

### Web search provider
Default: **Tavily** (`https://api.tavily.com/search`). LLM-native, returns clean markdown, free tier covers dev.

Make the search provider an interface so it can be swapped. Include optional implementations:
- `tavily` (default)
- `brave` (Brave Search API)
- `searxng` (self-hosted, good for homelab users)

Only `tavily` must ship in v1. The others are interface-compatible stubs to extend later.

---

## 2b. CLI surface

Caesar is a single command with two modes: interactive TUI (zero args) and one-shot (any args). No subcommands. A few flag-only utilities exist for config and debug.

### Invocation patterns
| Command | Behaviour |
|---|---|
| `caesar` | Launch the TUI. |
| `caesar <words...>` | One-shot: join args as prompt, run with default agent (`[ui].oneshot_agent`, default `quick`), web search enabled by default, stream to stdout, exit. |
| `caesar -a research <words...>` | One-shot with specific agent. |
| `caesar --no-search <words...>` | One-shot with web search disabled. |
| `caesar --init` | Scaffold a default `config.toml` at the XDG path and exit. Never overwrites. |
| `caesar --config <path> ...` | Override config path for this run. Applies to all modes. |
| `caesar --version` | Print version and exit. |
| `caesar --help` | Print flag summary and exit. |
| `caesar --print-config` | Dump the resolved config as TOML and exit. |
| `caesar --ping` | Send a test "hello" to the configured model and print the reply with usage. Useful for verifying auth. |
| `caesar --search-test <query>` | Debug: print raw search results from the configured provider. |
| `caesar --compact <session-id>` | Debug: force-compact a given session. |

### Disambiguation rules
- If the first token starts with `-`, parse it as a flag.
- If `--init`, `--version`, `--help`, `--search-test`, or `--compact` is present, run that utility and exit.
- Otherwise, treat all remaining non-flag args as the prompt, joined with single spaces.
- Shell quoting works as expected: `caesar "what is the capital of France"` sends the quoted string. `caesar what is the capital of France` also works and is how most invocations will look.

### No `init` or `config` subcommands
Intentional. Subcommands would collide with common prompt words (`caesar config manage permissions` would try to dispatch to a `config` subcommand). Flags-only keeps the bare-args prompt pattern unambiguous.

---

## 3. Directory layout

```
caesar/
├── cmd/
│   └── caesar/
│       └── main.go              # Cobra entrypoint, wires everything
├── internal/
│   ├── config/
│   │   ├── config.go            # Load + merge TOML config, env vars, flags
│   │   └── defaults.go          # Built-in defaults
│   ├── agent/
│   │   ├── agent.go             # Agent struct, registry, system prompts
│   │   └── prompts.go           # Default system prompts for each agent
│   ├── llm/
│   │   ├── client.go            # Wraps go-openai with Salad headers
│   │   ├── stream.go            # SSE streaming helpers
│   │   └── tokens.go            # Tokenizer wrapper
│   ├── search/
│   │   ├── search.go            # Provider interface
│   │   ├── tavily.go
│   │   ├── brave.go
│   │   └── searxng.go
│   ├── session/
│   │   ├── session.go           # Session model
│   │   ├── store.go             # SQLite operations
│   │   └── compact.go           # Context compression logic
│   ├── tool/
│   │   ├── tool.go              # Tool interface (function calling)
│   │   └── web_search.go        # Tool wrapper around search provider
│   ├── tui/
│   │   ├── tui.go               # Root Bubble Tea model
│   │   ├── chat.go              # Message history viewport
│   │   ├── input.go             # Input editor
│   │   ├── status.go            # Bottom status bar: tokens, model, agent
│   │   ├── commands.go          # Slash command parser
│   │   ├── keys.go              # Keybinds
│   │   └── theme.go             # Lipgloss styles
│   └── render/
│       └── markdown.go          # Glamour wrapper, tuned for dark/light
├── docs/
│   ├── README.md
│   ├── CONFIG.md
│   └── AGENTS.md
├── go.mod
├── go.sum
├── Makefile
└── .github/
    └── workflows/
        └── ci.yml               # lint + test on push
```

---

## 4. Configuration

Config lives at `$XDG_CONFIG_HOME/caesar/config.toml` (Linux/macOS) or `%APPDATA%\caesar\config.toml` (Windows). A `--config` flag overrides.

### Example config

```toml
# Salad AI Gateway connection
[gateway]
base_url = "https://your-endpoint.salad.cloud/v1"
api_key  = "${SALAD_API_KEY}"     # Supports env interpolation
# Header name for auth. Salad uses Salad-Api-Key.
# For the shared Salad AI Gateway use "Salad-Api-Key".
# For other OpenAI-compatible endpoints set to "Authorization" and prefix "Bearer ".
auth_header = "Salad-Api-Key"

# Default agent on launch
default_agent = "research"

# Context management
[context]
max_tokens          = 32768       # Model context window
compact_threshold   = 0.80        # Trigger compaction at 80% full
keep_last_turns     = 4           # Keep N most recent user+assistant pairs verbatim
compact_with_model  = "qwen3.5-9b" # Use the cheap model for summarisation

# Storage
[storage]
path = "~/.local/share/caesar/sessions.db"

# Web search
# Enabled for every agent by default. Toggle per-session in the TUI with Ctrl+W
# or with --no-search on a one-shot.
[search]
provider       = "tavily"
api_key        = "${TAVILY_API_KEY}"
max_results    = 5
enabled_default = true

# Agents
# All agents have web_search available by default. The session-level toggle
# controls whether the tool is actually offered to the model on a given turn.
[agents.research]
model       = "qwen3.5-35b-a3b"
temperature = 0.3
# system_prompt uses built-in default unless overridden here
# system_prompt = "..."

[agents.quick]
model       = "qwen3.5-9b"
temperature = 0.2

[agents.planner]
model       = "qwen3.5-35b-a3b"
temperature = 0.4

# UI
[ui]
theme           = "dark"           # dark | light | auto
render_markdown = true
show_token_bar  = true
show_cost       = false            # Salad is subscription-priced so usually off
oneshot_agent   = "quick"          # Agent used for `caesar <prompt>` one-shots
```

### Env var fallbacks
- `CAESAR_CONFIG` — alt config path.
- `SALAD_API_KEY` — used if `gateway.api_key` is unset.
- `TAVILY_API_KEY` — used if `search.api_key` is unset.

---

## 5. Agents

Three built-in agents. System prompts live in `internal/agent/prompts.go` and can be overridden in config.

**Web search is available to all three agents.** Whether the tool is actually offered to the model on a given turn is controlled by the session-level toggle (see section 7). The system prompts below are written to work whether search is on or off.

### 5.1 Research
- **Model**: `qwen3.5-35b-a3b` (MoE, strong reasoning).
- **Default behaviour**: Leans on web search heavily, cites sources, synthesises across results.

**System prompt (default):**
```
You are the Research agent in Caesar, a terminal research assistant powered by SaladCloud.

Your job is to answer questions thoroughly and accurately.

Rules:
- If the web_search tool is available, use it whenever the question involves current events, recent developments, specific people or companies, prices, versions, releases, or anything that could have changed recently.
- If the tool is not available, answer from your own knowledge and clearly flag any claims that might be stale.
- For settled general knowledge, you can answer directly even when search is available.
- When you search, synthesise across sources. Do not just restate one hit.
- Cite sources inline using [1], [2], ... and list the URLs at the end.
- Never invent URLs or citations. If you did not see it in a search result, do not cite it.
- Be concise. Short sentences. Skip throat-clearing. No corporate filler.
- If the user asks follow-ups on the same topic, reuse prior search context before searching again.
```

### 5.2 Quick Answers
- **Model**: `qwen3.5-9b`.
- **Default behaviour**: Fast, direct. Will use web search for quick factual lookups if the question needs it, but prefers to answer from its own knowledge.

**System prompt (default):**
```
You are the Quick Answers agent in Caesar.

Answer in one to three short sentences. No preamble. No disclaimers unless the answer is dangerous to get wrong.

If the web_search tool is available and the question needs current or specific information you don't know, do a single search and answer briefly with one citation. If you already know the answer, skip the search.

If the question clearly needs deeper research, say "this needs the research agent" in one sentence and stop.
```

### 5.3 Planner
- **Model**: `qwen3.5-35b-a3b`.
- **Default behaviour**: Breaks problems into structured plans. Will search if it needs up-to-date context on unfamiliar domains.

**System prompt (default):**
```
You are the Planner agent in Caesar.

Your job is to take a goal or problem and break it into a clear, ordered plan.

Format every plan like this:

GOAL: <one-line restatement of the user's goal>

ASSUMPTIONS:
- <assumption 1>
- <assumption 2>

STEPS:
1. <step>
2. <step>
3. <step>

RISKS:
- <thing that could go wrong>

If the web_search tool is available and the goal touches an unfamiliar domain, current regulations, product choices, or anything recent, do up to two searches to ground the plan before writing it.

If the goal is ambiguous, ask at most two clarifying questions before planning. Do not pad.
```

### Switching agents
- In the TUI: press **`Tab`** to cycle through agents (research → quick → planner → research).
- Slash command `/agent research|quick|planner` jumps directly.
- Status bar shows the active agent.
- Switching mid-session keeps the message history. The new agent sees the same history with its own system prompt prepended.

---

## 6. Context management

### 6.1 Token tracking
- After every response, read `usage.prompt_tokens`, `usage.completion_tokens`, `usage.total_tokens` from the API response.
- Persist the running total on the session row.
- Display in status bar as `tokens: 12,340 / 32,768 (37%)` with a coloured bar that goes green → yellow → red as it fills.

### 6.2 Pre-send estimation
- Before sending, estimate current payload with tiktoken-go (`cl100k_base` encoding). Not exact for Qwen but consistent enough for threshold decisions.
- Formula: sum token counts of all messages including the new user message.

### 6.3 Auto-compaction
Trigger when estimated tokens exceed `context.compact_threshold * context.max_tokens`.

**Algorithm:**
1. Identify messages to compact: everything except the last `keep_last_turns` user+assistant pairs and the system prompt.
2. Call `context.compact_with_model` (default `qwen3.5-9b`) with a summarisation prompt over the messages to compact.
3. Replace those messages in the live context with a single `system` message: `"[Earlier conversation summary: <summary>]"`.
4. Keep the full originals in SQLite. The compact only affects the in-memory prompt sent to the API.
5. Show a `↯ context compacted` indicator in the status bar for 3 seconds.

**Summarisation prompt:**
```
Summarise this conversation into a concise briefing that preserves:
- Key facts discovered
- User preferences expressed
- Open questions and commitments
- Any URLs cited
Keep under 400 words. Third person. Bullet points allowed.
```

### 6.4 Manual compaction
- Slash command `/compact` runs the same flow regardless of threshold.
- Slash command `/clear` drops history entirely and starts a fresh turn with the same agent.

---

## 7. Tools (function calling)

Use the OpenAI tool-calling format (Salad endpoints support it through the Qwen models).

### 7.1 Web search toggle

Web search is a **session-level toggle**, not a per-agent capability. Every agent can use it, but the user controls whether it's actually offered to the model on a given turn.

**Toggle states:**
- **On** (default at startup, from `search.enabled_default`): tool is included in the request payload, model can call it.
- **Off**: tool is not included in the request payload. Model cannot search even if it wants to.

**How the user toggles:**
- In the TUI: press `Ctrl+W`. Takes effect on the next prompt sent.
- In a one-shot: `caesar --no-search <prompt>` disables for that run.
- Slash command: `/search on|off|toggle`.

**Visibility:**
- Status bar shows `🔎 on` (green) or `🔎 off` (dim/struck through).
- Transient toast on toggle: `web search disabled · next prompt will not search`.

**Implementation:**
- Toggle state lives on the session model in memory.
- Before each request, if the toggle is on AND a valid search provider is configured, include the `web_search` tool in the request's `tools` array.
- If off, send `tools: []` (or omit the field).
- No model-level awareness of the toggle is needed. Not offering the tool is the enforcement.

### 7.2 `web_search` tool
**Schema:**
```json
{
  "type": "function",
  "function": {
    "name": "web_search",
    "description": "Search the web for up-to-date information. Use for current events, recent releases, prices, specific people or products, or anything that might have changed since training.",
    "parameters": {
      "type": "object",
      "properties": {
        "query": {
          "type": "string",
          "description": "Short keyword query, 3-6 words. No quotes or operators."
        },
        "max_results": {
          "type": "integer",
          "description": "Max results to return, 1-10. Default 5.",
          "default": 5
        }
      },
      "required": ["query"]
    }
  }
}
```

**Execution:**
1. Model returns a tool call.
2. TUI shows a collapsed indicator: `🔎 searching: "<query>"`.
3. Call the configured search provider. Return the top N results as a JSON array of `{title, url, snippet, published_date}`.
4. Post the tool result back to the model.
5. The model writes the final answer with citations.

### 7.3 Tool loop
- Max 3 tool calls per user turn. Configurable via `[agents.<name>].max_tool_calls`.
- Stream the final assistant message once the model stops calling tools.

---

## 8. TUI layout

Follow opencode's visual pattern.

```
┌──────────────────────────────────────────────────────────────┐
│ Caesar · session: research_q3_ai · agent: research        │  <- header
├──────────────────────────────────────────────────────────────┤
│                                                              │
│  you: what's new with RNP-023?                               │
│                                                              │
│  🔎 web_search query="RNP-023 Render Network vote"           │
│                                                              │
│  assistant: RNP-023 is the SaladCloud integration            │
│  proposal. As of ..., it passed governance stages [1][2].    │
│                                                              │
│                                                              │
│                                  [1] render.com/rnp-023      │
│                                  [2] ...                     │
├──────────────────────────────────────────────────────────────┤
│ > ask something or /command                                  │  <- input
│                                                              │
├──────────────────────────────────────────────────────────────┤
│ research · qwen3.5-35b-a3b · 🔎 on · ████▌  12k/32k (37%) · ready │  <- status
└──────────────────────────────────────────────────────────────┘
```

### Layout rules (match opencode)
- Max content width 80 characters, centred.
- Vertical flex: header (1 line), chat viewport (flex), input (3-6 lines, grows with content), status bar (1 line).
- Full markdown rendering in assistant messages via Glamour.
- Tool calls rendered as collapsible blocks, collapsed by default.

### Keybinds
| Key | Action |
|---|---|
| `Enter` | Send message |
| `Shift+Enter` | Newline in input |
| `Tab` | Cycle agent (research → quick → planner → research) |
| `Ctrl+W` | Toggle web search on/off for next prompt |
| `Ctrl+C` | Cancel current stream. Second press quits. |
| `Ctrl+D` | Quit |
| `Ctrl+L` | Clear screen (keeps history) |
| `Ctrl+N` | New session |
| `Ctrl+R` | Load previous session (fzf-style picker) |
| `Ctrl+K` | Command palette (all slash commands) |
| `PgUp`/`PgDn` | Scroll chat |
| `Esc` | Exit command palette / cancel picker |

**Keybind notes:**
- `Tab` only cycles agents when the input is empty or has no focus. When the input has focus and is non-empty, `Tab` inserts a tab character (or can be left as agent-cycle with the trade-off documented). Default behaviour: cycle agent whenever `Tab` is pressed, since this matches opencode and code indentation isn't a common use case for a chat input.
- `Ctrl+W` overrides the default terminal/readline "delete previous word" behaviour inside the Caesar input. This is intentional and matches the app-owns-the-terminal pattern that opencode uses.

### Slash commands
| Command | Action |
|---|---|
| `/agent <name>` | Switch agent |
| `/model <name>` | Override model for current agent |
| `/search on\|off\|toggle` | Toggle web search |
| `/new` | New session |
| `/load` | Open session picker |
| `/sessions` | List sessions |
| `/clear` | Clear history |
| `/compact` | Force compaction |
| `/export [md\|json]` | Export session to file, default md |
| `/tokens` | Print detailed token breakdown |
| `/config` | Print active config |
| `/help` | Show commands |
| `/quit` | Exit |

---

## 9. Storage schema

SQLite, one file. Tables below.

```sql
CREATE TABLE sessions (
    id            TEXT PRIMARY KEY,      -- ulid
    title         TEXT NOT NULL,
    agent         TEXT NOT NULL,
    model         TEXT NOT NULL,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL,
    total_prompt_tokens     INTEGER NOT NULL DEFAULT 0,
    total_completion_tokens INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE messages (
    id           TEXT PRIMARY KEY,       -- ulid
    session_id   TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    role         TEXT NOT NULL,          -- system | user | assistant | tool
    content      TEXT NOT NULL,
    tool_calls   TEXT,                   -- JSON, nullable
    tool_call_id TEXT,                   -- for role=tool
    prompt_tokens     INTEGER,
    completion_tokens INTEGER,
    compacted    INTEGER NOT NULL DEFAULT 0,  -- 1 if superseded by a summary
    created_at   DATETIME NOT NULL
);

CREATE INDEX idx_messages_session ON messages(session_id, created_at);

CREATE TABLE summaries (
    id             TEXT PRIMARY KEY,
    session_id     TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    replaces_from  TEXT NOT NULL,        -- message id range start
    replaces_to    TEXT NOT NULL,        -- message id range end
    summary_text   TEXT NOT NULL,
    created_at     DATETIME NOT NULL
);
```

- Use [ulid](https://github.com/oklog/ulid) for IDs. Sortable and opaque.
- Session title auto-generated from first user message (first 50 chars) unless set via `/rename`.

---

## 10. Implementation milestones

Build in this order. Each milestone is independently testable and demoable.

### Milestone 0 — Project skeleton
- [ ] `go mod init github.com/<you>/caesar`
- [ ] Create directory structure from section 3.
- [ ] Add Makefile with `build`, `run`, `test`, `lint`, `tidy`.
- [ ] Add `.golangci.yml` with sensible defaults.
- [ ] Add GitHub Actions CI: `go build`, `go test`, `golangci-lint run`.
- [ ] Cobra skeleton with a single `caesar` command that prints a banner and exits.

**Done when:** `make build && ./caesar --version` prints a version string.

### Milestone 1 — Config loader
- [ ] TOML parser with env var interpolation (`${FOO}` expansion).
- [ ] Layered loading: defaults → config file → env vars → flags.
- [ ] `--config` flag.
- [ ] `caesar --print-config` flag that dumps the resolved config as TOML.
- [ ] Unit tests for: missing file uses defaults, env expansion, flag overrides.

**Done when:** `caesar --print-config` shows a populated config from a sample file.

### Milestone 2 — LLM client
- [ ] `llm.Client` wrapping go-openai with:
  - Configurable base URL
  - Configurable auth header name (to support `Salad-Api-Key`)
  - Custom `http.Client` with sane timeouts (connect 10s, idle 60s, no overall deadline so streams work)
- [ ] `Chat(ctx, model, messages, tools, stream=true)` returning a channel of delta events.
- [ ] Parse `usage` from final chunk.
- [ ] `caesar --ping` flag: sends a one-shot "hello" to the configured model and prints the reply with token usage.
- [ ] Unit tests with a mock server (httptest).

**Done when:** `caesar --ping -m qwen3.5-9b` streams a reply from your real Salad endpoint and prints token counts.

### Milestone 3 — Storage
- [ ] SQLite migrations embedded with `//go:embed`.
- [ ] Open, auto-migrate on first run.
- [ ] `session.Store` with: `Create`, `Get`, `List`, `AppendMessage`, `RecentMessages(sessionID, limit)`, `Rename`, `Delete`.
- [ ] Integration tests using a temp SQLite file.

**Done when:** a unit test creates a session, appends 3 messages, reads them back, and asserts order.

### Milestone 4 — Agent registry + one-shot mode
- [ ] `agent.Agent` struct: name, model, temperature, system prompt.
- [ ] Built-in defaults for the three agents (prompts from section 5).
- [ ] Config merging: user overrides beat built-ins.
- [ ] Root-command arg parsing:
  - `caesar` (no args) → reserved for TUI in milestone 9. For now, prints "TUI not implemented yet" and exits 0.
  - `caesar <words...>` → joins args as prompt, runs one-shot with `[ui].oneshot_agent` (default `quick`).
  - Flags that modify a one-shot: `-a|--agent <name>`, `-n|--no-search`.
  - Flag-only subcommands: `--init` (scaffold config), `--config <path>` (override config path), `--version`.
- [ ] One-shot streams response to stdout.
- [ ] Writes session to SQLite with a title like `oneshot: <first 40 chars>`.

**Done when:** `caesar what is 2 plus 2` returns a single streaming reply in under 2 seconds and creates a session row. `caesar -a research "recent news on X"` routes to the research agent.

### Milestone 5 — Tokenizer and status accounting
- [ ] `llm.CountTokens(model, messages) int` using tiktoken-go `cl100k_base`.
- [ ] After each turn, update session totals with exact usage from API.
- [ ] One-shot mode prints a token usage summary line at the end.

**Done when:** `caesar what is vectoring` prints the reply followed by a line like `used 142 prompt + 38 completion = 180 tokens`.

### Milestone 6 — Web search provider
- [ ] `search.Provider` interface: `Search(ctx, query, maxResults) ([]Result, error)`.
- [ ] Tavily implementation.
- [ ] Brave stub that returns `ErrNotImplemented`.
- [ ] SearXNG stub.
- [ ] Debug subcommand `caesar --search-test "query"` prints 5 formatted results. Used for manual verification only.
- [ ] Unit tests with httptest mock of Tavily.

**Done when:** `caesar --search-test "claude 4.7 release"` prints 5 formatted results.

### Milestone 7 — Tool loop + per-session search toggle
- [ ] `tool.Tool` interface: `Name()`, `Schema()`, `Execute(ctx, args) (string, error)`.
- [ ] `web_search` tool wraps the search provider.
- [ ] Session state carries a `searchEnabled bool`, initialised from `search.enabled_default`.
- [ ] LLM client request-builder: include `web_search` in `tools` only when `searchEnabled` is true AND a provider is configured.
- [ ] LLM client handles tool call loop: up to N iterations, feed tool results back in.
- [ ] In one-shot mode, `--no-search` flips `searchEnabled` to false for that run.
- [ ] Tests: search on → tool offered; search off → tool absent; one tool call; multi tool call; max iterations hit.

**Done when:** `caesar "current UK base rate"` returns a cited answer. `caesar --no-search "current UK base rate"` returns a plain answer with no search and no citations.

### Milestone 8 — Compaction
- [ ] `session.Compact(sessionID, keepLast, summaryModel)`:
  - Reads all non-compacted messages
  - Splits into "to compact" and "to keep"
  - Calls summarisation prompt against `summaryModel`
  - Inserts `summaries` row
  - Marks replaced messages as `compacted = 1`
- [ ] Pre-send hook in `llm.Client`: if estimated token count exceeds threshold, auto-trigger compaction.
- [ ] Debug flag `caesar --compact <session-id>` for manual trigger.
- [ ] Test: create a fake session with 50 messages, compact to keep last 2 pairs, assert only summary + 4 messages are in the live view.

**Done when:** a long-running session auto-compacts before hitting the model's context limit, and resumed conversations stay coherent.

### Milestone 9 — TUI shell
- [ ] Bubble Tea model with the four-pane layout.
- [ ] Header, chat viewport, input textarea, status bar.
- [ ] Lipgloss theme with dark/light variants.
- [ ] Window resize handling.
- [ ] No LLM calls yet. Just renders a static "hello" message.

**Done when:** `caesar` launches the TUI, window resizes cleanly, `Ctrl+C`/`Ctrl+D` quits.

### Milestone 10 — TUI chat loop
- [ ] Input textarea accepts messages. Enter sends, Shift+Enter adds newline.
- [ ] Sent messages appear in the chat viewport styled as "you:".
- [ ] Responses stream into the viewport styled as "assistant:" with Glamour markdown.
- [ ] Spinner in status bar while waiting for first token.
- [ ] `Ctrl+C` cancels an in-flight stream without quitting.
- [ ] `Tab` cycles the active agent. Status bar updates immediately.
- [ ] `Ctrl+W` toggles `searchEnabled` on the session. Status bar updates immediately. Transient toast shown for ~2 seconds.

**Done when:** you can hold a natural conversation, press `Tab` to switch from quick to research mid-chat, press `Ctrl+W` to turn off search, send a prompt, and see it go out with no tools attached.

### Milestone 11 — Status bar + token bar
- [ ] Live status bar: `<agent> · <model> · <search_indicator> · <token_bar> · <state>`.
- [ ] Token bar: 10-cell progress bar, colour-coded (green ≤50%, yellow 50–80%, red >80%).
- [ ] Search indicator: `🔎 on` (green) / `🔎 off` (dim).
- [ ] Updates after each response and after any toggle.
- [ ] `/tokens` prints detailed breakdown: prompt, completion, compacted, total.

**Done when:** long chats show the bar filling and changing colour. Pressing `Ctrl+W` flips the search indicator instantly.

### Milestone 12 — Slash commands
- [ ] Parser that recognises `/cmd args...` in the input.
- [ ] Implement all commands from section 8.
- [ ] `/load` opens a picker (use [huh](https://github.com/charmbracelet/huh) or a simple list component) of recent sessions.
- [ ] `/export md` writes `session-<id>.md` to `cwd` with a clean transcript.

**Done when:** you can start a session, switch agents twice, compact, export to markdown, and reload from disk.

### Milestone 13 — Tool UI
- [ ] Render tool calls as a collapsible block: `🔎 web_search("<query>") · 5 results`.
- [ ] Blocks are collapsed by default. Expand with `Enter` when the block is focused, or with `/expand` / `/collapse` commands.
- [ ] Focus moves between tool blocks with `Ctrl+J`/`Ctrl+K` (down/up) — `Tab` stays bound to agent cycling.
- [ ] Search results show title + URL, not full snippet, to stay compact.

**Done when:** research-agent replies in the TUI visibly show each web search with a tidy block, expandable on demand, without the Tab-vs-agent-cycle conflict.

### Milestone 14 — Auto-compaction in TUI
- [ ] Show a transient `↯ context compacted` badge in the status bar for 3 seconds when it fires.
- [ ] Do not block the UI while compaction runs. Spinner in status bar.

**Done when:** during a 30-turn conversation the TUI auto-compacts mid-session and the user sees a visible notification without their input being blocked.

### Milestone 15 — Polish + docs
- [ ] Write `docs/README.md` with install, config, quick start.
- [ ] Write `docs/CONFIG.md` documenting every option.
- [ ] Write `docs/AGENTS.md` with system prompt examples and customisation guide.
- [ ] Release GitHub Action: `goreleaser` builds binaries for macOS (arm64, amd64), Linux (amd64, arm64), Windows (amd64).
- [ ] Demo gif or asciinema recording for the README.

**Done when:** a fresh user can `brew install caesar` or download a binary, set two env vars, and be chatting in under 60 seconds.

---

## 11. Acceptance criteria for v1.0

- Launches into a working TUI with `caesar` after a valid config and `SALAD_API_KEY` are set.
- Three agents work out of the box with Qwen models on SaladCloud.
- Web search is enabled by default for every agent and can be toggled on/off with `Ctrl+W` in the TUI or `--no-search` on a one-shot. Toggle state is visible in the status bar.
- `Tab` cycles through agents in the TUI.
- One-shot mode works: `caesar what is vectoring` returns a single streaming reply with search enabled by default, then exits.
- Token usage is visible and accurate per session.
- Auto-compaction triggers before hitting the model's context limit and preserves conversational continuity.
- Sessions persist across restarts. `/load` works.
- All slash commands from section 8 are implemented.
- `make build` produces a single static binary under 30 MB.
- CI green on PR.
- Test coverage on `internal/agent`, `internal/llm`, `internal/session`, `internal/search` above 70%.

---

## 12. Stretch features (post v1.0)

Drop any of these into a v1.1 milestone if time allows.

- **Themes**: multiple lipgloss themes, select via `/theme`.
- **Keyboard macros**: repeat last prompt with Up arrow in empty input.
- **Attachment support**: paste file paths, TUI reads them and appends to prompt.
- **Cost tracking**: if Salad exposes per-token cost later, show `$0.0032` in status.
- **Pluggable agents**: drop a `.toml` file in `~/.config/caesar/agents/` to register a new agent.
- **Export to Notion**: direct export of sessions as Notion pages (matches your existing MCP setup).
- **Tool: calculator**, **tool: wolfram**, **tool: arxiv_search** — cheap and useful for research.
- **Voice input**: pipe from whisper.cpp locally, only on Linux first.
- **Headless mode**: `caesar serve` exposes an OpenAI-compatible endpoint that routes to the configured agent, making Caesar itself a mini gateway.

The last one is a particularly good demo of how Salad's gateway composes.

---

## 13. Implementation notes for the coding agent

Read before starting.

- **Run `go mod tidy` after every new dependency.**
- **Do not log to stdout** while the TUI is running. The TUI owns stdout. Use `slog` writing to `~/.cache/caesar/caesar.log`.
- **Use `context.Context` everywhere**. Streams must be cancellable from the TUI.
- **Streaming tool calls**: the model streams tool calls in the final chunk. Buffer the stream, detect `finish_reason == "tool_calls"`, execute tools, then continue the loop. Do not re-render the user-visible message until after the tool loop settles.
- **Auth header quirk**: go-openai's default auth prepends `Bearer `. For `Salad-Api-Key` you do not want that prefix. Implement a custom transport or set the header directly using `WithHeader` on the client config.
- **Tokenizer caveat**: tiktoken `cl100k_base` will undercount for Qwen. Treat the pre-send estimate as a floor. Lean on actual `usage` from responses for the authoritative count. Target compaction threshold 80% to leave headroom.
- **Do not auto-create config files on first run**. Print a helpful message pointing at `caesar --init` which scaffolds one.
- **Error UX**: on auth failure or 429, show the error inline in the chat viewport in a red bordered block, do not crash the TUI.
- **Respect `NO_COLOR` env var** for colour output.
- **Respect `$TERM`**: fall back to plain mode if the terminal is a dumb term.
- **Never put the Salad API key in logs, exports, or error messages.** Mask it as `sk-...{last 4}`.

---

## 14. First prompts for the coding agent

Paste these in order when handing to Claude Code or opencode.

> **Prompt 1 (skeleton):**
> Read `BUILD_PLAN.md`. Implement Milestone 0 and Milestone 1. Use the directory structure from section 3 exactly. Include a Makefile, a golangci.yml, and a GitHub Actions workflow. Write unit tests for the config loader. Stop when `caesar --print-config` works against a sample config.

> **Prompt 2 (LLM client):**
> Read `BUILD_PLAN.md` section 4 and 10.2. Implement Milestone 2. The `auth_header` quirk in section 13 is important: do not prepend `Bearer ` when the header is `Salad-Api-Key`. Add a `caesar --ping` flag. Write a mock-server test.

> **Prompt 3 (storage + one-shot):**
> Read `BUILD_PLAN.md` sections 9 and 5. Implement Milestones 3 and 4 together. After this is done I should be able to run `caesar what is 2 plus 2` and see a streaming reply plus token usage, with a session written to SQLite. `caesar` on its own should print a placeholder message for now (the TUI comes later).

> **Prompt 4 (search + tools + toggle):**
> Read sections 6 and 7. Implement Milestones 5, 6, 7 together. Use Tavily as the default. After this is done `caesar "current UK base rate"` should return an answer with citations, and `caesar --no-search "current UK base rate"` should return a plain answer with no citations and no search calls.

> **Prompt 5 (compaction):**
> Read section 6. Implement Milestone 8. After this I should be able to force a compaction with `caesar --compact <session-id>` and see it happen automatically on long sessions.

> **Prompt 6 (TUI):**
> Read sections 8 and 10. Implement Milestones 9, 10, 11 together. Match opencode's visual layout as closely as possible. Use Glamour for markdown. Wire `Tab` to cycle agents and `Ctrl+W` to toggle web search. Remember the keybinds table in section 8.

> **Prompt 7 (commands + tool UI):**
> Implement Milestones 12 and 13. All slash commands must work.

> **Prompt 8 (polish):**
> Implement Milestones 14 and 15. Produce the docs, CI workflow, and goreleaser config. I need a macOS arm64 binary, Linux amd64 binary, and Windows amd64 binary from the release pipeline.

---

## 15. Open decisions to confirm before kickoff

Things worth nailing down before handing this to a coding agent:

1. **Repo visibility.** Public from day one, or private until v1.0?
2. **License.** MIT is the usual for Salad-adjacent tooling. Confirm.
3. **Search provider for v1.** Tavily is recommended. If you want fully open-source, swap default to a self-hosted SearXNG instance.
4. **Default context window (`context.max_tokens`).** The Qwen 3.5 recipes on Salad are configured for 262144 tokens per the opencode docs. 32768 is a conservative default. Raise if you know your deployment supports it.
5. **Gateway model vs self-hosted.** Are you pointing at the managed Salad AI Gateway (shared endpoint) or a self-hosted container group endpoint? Config supports both but the sample URL needs updating.

Once these are locked, hand the file to the coding agent and go.
