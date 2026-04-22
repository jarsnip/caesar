# Agents

Caesar ships three built-in agents. Switch with `Tab` in the TUI or `/agent <name>`.

## Built-in agents

### `research`

Deep research agent. Leans heavily on web search, synthesises across sources, and cites them inline. Use for complex questions where accuracy matters.

- Model: `qwen3.5-35b-a3b`
- Temperature: `0.3`
- Web search: aggressive (up to 3 tool calls)

### `quick`

Fast, direct answers in 1–3 sentences. Minimal web search — only for fresh facts like prices or current events.

- Model: `qwen3.5-9b`
- Temperature: `0.2`
- Web search: light

### `planner`

Breaks problems into structured, step-by-step plans. Good for project planning, debugging strategies, and decision trees.

- Model: `qwen3.5-35b-a3b`
- Temperature: `0.4`
- Web search: as needed

## Switching agents

**TUI:** `Tab` cycles through agents. Status bar shows the active agent.  
**TUI slash command:** `/agent research`  
**One-shot flag:** `caesar -a research "your question"`  
**Default:** set `default_agent` in config.

## Customising agents

Override any agent's model, temperature, max tool calls, or system prompt in `config.toml`:

```toml
[agents.research]
model          = 'your-model'
temperature    = 0.1
max_tool_calls = 5
system_prompt  = 'You are a financial research analyst...'
```

System prompt overrides replace the built-in prompt entirely.
