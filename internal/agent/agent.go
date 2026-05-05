package agent

import "github.com/jarsnip/caesar/internal/config"

// Agent holds the resolved configuration for a single agent.
type Agent struct {
	Name         string
	Model        string
	Temperature  float64
	SystemPrompt string
	MaxToolCalls int
}

// builtins defines the default agent configurations.
//
// Models map to the SaladCloud AI Gateway catalog:
//   - qwen3.5-35b-a3b   (MoE, fast)
//   - qwen3.5-27b       (dense, strongest reasoning)
//   - qwen3.5-9b        (small, cheap)
//   - llama-3.1-8b-instruct
//   - mistral-7b-0.3-instruct
var builtins = map[string]*Agent{
	"research": {
		Name:         "research",
		Model:        "qwen3.5-27b",
		Temperature:  0.3,
		SystemPrompt: promptResearch,
		MaxToolCalls: 3,
	},
	"quick": {
		Name:         "quick",
		Model:        "qwen3.5-9b",
		Temperature:  0.2,
		SystemPrompt: promptQuick,
		MaxToolCalls: 3,
	},
	"planner": {
		Name:         "planner",
		Model:        "qwen3.5-27b",
		Temperature:  0.4,
		SystemPrompt: promptPlanner,
		MaxToolCalls: 3,
	},
}

// Registry holds the resolved set of agents for this run.
type Registry struct {
	agents map[string]*Agent
}

// NewRegistry builds a Registry by merging built-in agents with any overrides
// from the user's config. Config values win; missing fields fall back to built-ins.
func NewRegistry(cfg *config.Config) *Registry {
	agents := make(map[string]*Agent, len(builtins))

	for name, builtin := range builtins {
		a := *builtin // copy
		if override, ok := cfg.Agents[name]; ok {
			if override.Model != "" {
				a.Model = override.Model
			}
			if override.Temperature != 0 {
				a.Temperature = override.Temperature
			}
			if override.SystemPrompt != "" {
				a.SystemPrompt = override.SystemPrompt
			}
			if override.MaxToolCalls != 0 {
				a.MaxToolCalls = override.MaxToolCalls
			}
		}
		agents[name] = &a
	}

	// Register any fully custom agents defined only in config (not in builtins).
	for name, override := range cfg.Agents {
		if _, exists := agents[name]; !exists {
			agents[name] = &Agent{
				Name:         name,
				Model:        override.Model,
				Temperature:  override.Temperature,
				SystemPrompt: override.SystemPrompt,
				MaxToolCalls: override.MaxToolCalls,
			}
		}
	}

	return &Registry{agents: agents}
}

// Get returns the named agent, or false if not found.
func (r *Registry) Get(name string) (*Agent, bool) {
	a, ok := r.agents[name]
	return a, ok
}

// Names returns all registered agent names.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.agents))
	for n := range r.agents {
		names = append(names, n)
	}
	return names
}
