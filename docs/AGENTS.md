# Agents

Caesar ships three built-in agents. Switch with `Tab` in the TUI or `/agent <name>`.

## Built-in agents

### `research`

Deep research agent. Leans heavily on web search, synthesises across sources, and cites them inline. Use for complex questions where accuracy matters.

- Model: `qwen3.5-27b`
- Temperature: `0.3`
- Web search: aggressive (up to 3 tool calls)

### `quick`

Fast, direct answers in 1–3 sentences. Minimal web search — only for fresh facts like prices or current events.

- Model: `qwen3.5-9b`
- Temperature: `0.2`
- Web search: light

### `planner`

Breaks problems into structured, step-by-step plans. Good for project planning, debugging strategies, and decision trees.

- Model: `qwen3.5-27b`
- Temperature: `0.4`
- Web search: as needed

## Available gateway models

The SaladCloud AI Gateway exposes the following models. Any of them is a valid value for `model` under `[agents.*]` or `compact_with_model`:

| Model ID | Profile |
|----------|---------|
| `qwen3.5-27b` | Dense 27B — strongest reasoning per token; default for `research` and `planner`. |
| `qwen3.5-35b-a3b` | MoE 35B with 3B active — fastest of the heavy class; trade-off on reasoning depth. |
| `qwen3.5-9b` | Dense 9B — cheapest and fastest; default for `quick` and context compaction. |
| `llama-3.1-8b-instruct` | Llama 3.1 8B Instruct — solid all-rounder, good multilingual coverage. |
| `mistral-7b-0.3-instruct` | Mistral 7B 0.3 Instruct — lightweight European-leaning alternative. |

The authoritative list lives in the [SaladCloud AI Gateway docs](https://docs.salad.com/ai-gateway/explanation/overview); confirm the exact `model_id` strings there if anything 404s.

## Switching agents

**TUI:** `Tab` cycles through agents. Status bar shows the active agent.  
**TUI slash command:** `/agent research`  
**One-shot flag:** `caesar -a research "your question"`  
**Default:** set `default_agent` in config.

## Customising agents

Override any agent's model, temperature, max tool calls, or system prompt in `config.toml`:

```toml
[agents.research]
model          = 'qwen3.5-35b-a3b'   # swap to the MoE if you want speed
temperature    = 0.1
max_tool_calls = 5
system_prompt  = 'You are a financial research analyst...'
```

You can also declare entirely new agents:

```toml
[agents.fast]
model          = 'mistral-7b-0.3-instruct'
temperature    = 0.2
max_tool_calls = 1
system_prompt  = 'Answer in one sentence. Cite a source if you used search.'
```

System prompt overrides replace the built-in prompt entirely.
