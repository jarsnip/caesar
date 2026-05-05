package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	openai "github.com/sashabaranov/go-openai"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/jarsnip/caesar/internal/agent"
	"github.com/jarsnip/caesar/internal/config"
	"github.com/jarsnip/caesar/internal/llm"
	"github.com/jarsnip/caesar/internal/search"
	"github.com/jarsnip/caesar/internal/session"
	"github.com/jarsnip/caesar/internal/tool"
	"github.com/jarsnip/caesar/internal/tui"
)

var version = "dev"

func main() {
	var (
		configPath     string
		printConfig    bool
		ping           bool
		init_          bool
		nonInteractive bool
		agentName      string
		noSearch       bool
		searchTest     string
	)

	root := &cobra.Command{
		Use:           "caesar [prompt...]",
		Short:         "Terminal-native research and quick-answers AI chat",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			// --version
			if v, _ := cmd.Flags().GetBool("version"); v {
				fmt.Printf("caesar %s\n", version)
				return nil
			}

			cfg, err := config.Load(configPath)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			if init_ {
				return runInit(cfg, configPath, nonInteractive)
			}

			if printConfig {
				data, err := toml.Marshal(cfg)
				if err != nil {
					return fmt.Errorf("marshal config: %w", err)
				}
				fmt.Print(string(data))
				return nil
			}

			if ping {
				return runPing(cfg)
			}

			if searchTest != "" {
				return runSearchTest(cmd.Context(), cfg, searchTest)
			}

			if len(args) == 0 {
				return tui.Run(cfg)
			}

			prompt := strings.Join(args, " ")
			return runOneShot(cmd.Context(), cfg, prompt, agentName, noSearch)
		},
	}

	root.PersistentFlags().StringVar(&configPath, "config", "", "config file (default: $LOCALAPPDATA/caesar/config.toml)")
	root.Flags().BoolVar(&printConfig, "print-config", false, "dump resolved config as TOML and exit")
	root.Flags().BoolVar(&ping, "ping", false, "send a test prompt to the configured model and print the reply")
	root.Flags().BoolVar(&init_, "init", false, "scaffold a default config.toml and exit (never overwrites)")
	root.Flags().BoolVar(&nonInteractive, "non-interactive", false, "with --init, skip the prompt wizard and write a static template")
	root.Flags().BoolP("version", "v", false, "print version and exit")
	root.Flags().StringVarP(&agentName, "agent", "a", "", "agent to use for one-shot (research|quick|planner)")
	root.Flags().BoolVarP(&noSearch, "no-search", "n", false, "disable web search for this one-shot")
	root.Flags().StringVar(&searchTest, "search-test", "", "debug: print search results for query and exit")

	root.AddCommand(versionCmd())

	ctx := context.Background()
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// ─── one-shot ───────────────────────────────────────────────────────────────

func runOneShot(ctx context.Context, cfg *config.Config, prompt, agentFlag string, noSearch bool) error {
	if cfg.Gateway.BaseURL == "" {
		return fmt.Errorf("gateway.base_url is not set — run 'caesar --init' to scaffold a config")
	}
	if cfg.Gateway.APIKey == "" {
		return fmt.Errorf("gateway.api_key / SALAD_API_KEY is not set")
	}

	registry := agent.NewRegistry(cfg)

	name := agentFlag
	if name == "" {
		name = cfg.UI.OneshotAgent
	}
	if name == "" {
		name = cfg.DefaultAgent
	}
	ag, ok := registry.Get(name)
	if !ok {
		return fmt.Errorf("unknown agent %q (available: %s)", name, strings.Join(registry.Names(), ", "))
	}

	store, err := session.Open(cfg.Storage.Path)
	if err != nil {
		return fmt.Errorf("open session store: %w", err)
	}
	defer store.Close()

	title := "oneshot: " + truncate(prompt, 40)
	sess, err := store.Create(ctx, title, ag.Name, ag.Model)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}

	if err := store.AppendMessage(ctx, &session.Message{
		SessionID: sess.ID,
		Role:      "user",
		Content:   prompt,
	}); err != nil {
		return fmt.Errorf("save user message: %w", err)
	}

	messages := []llm.Message{
		{Role: "system", Content: ag.SystemPrompt},
		{Role: "user", Content: prompt},
	}

	// Build search provider and the web_search tool if search is enabled.
	var (
		wsTool   *tool.WebSearch
		oaiTools []openai.Tool
	)
	if !noSearch && cfg.Search.EnabledDefault && cfg.Search.APIKey != "" {
		var provider search.Provider
		switch cfg.Search.Provider {
		case "tavily", "":
			provider = search.NewTavily(cfg.Search.APIKey)
		}
		if provider != nil {
			wsTool = tool.NewWebSearch(provider)
			oaiTools = []openai.Tool{wsTool.Schema()}
		}
	}

	client := llm.New(cfg.Gateway.BaseURL, cfg.Gateway.AuthHeader, cfg.Gateway.APIKey)

	maxIter := ag.MaxToolCalls
	if maxIter <= 0 {
		maxIter = 3
	}

	var (
		totalUsage llm.Usage
		finalReply strings.Builder
	)

	for toolsLeft := maxIter; ; toolsLeft-- {
		// Stop offering tools when budget is exhausted (forces a plain response).
		currentTools := oaiTools
		if toolsLeft <= 0 {
			currentTools = nil
		}

		ch := client.Chat(ctx, ag.Model, messages, currentTools)

		var (
			contentBuf strings.Builder
			toolCalls  []llm.ToolCall
			usage      *llm.Usage
		)

		for ev := range ch {
			switch {
			case ev.Err != nil:
				return fmt.Errorf("stream: %w", ev.Err)
			case ev.Usage != nil:
				usage = ev.Usage
			case ev.ToolCalls != nil:
				toolCalls = ev.ToolCalls
			case ev.Delta != "":
				fmt.Print(ev.Delta)
				contentBuf.WriteString(ev.Delta)
			}
		}

		if usage != nil {
			totalUsage.PromptTokens += usage.PromptTokens
			totalUsage.CompletionTokens += usage.CompletionTokens
			totalUsage.TotalTokens += usage.TotalTokens
		}

		if len(toolCalls) == 0 || toolsLeft <= 0 {
			finalReply.WriteString(contentBuf.String())
			fmt.Println()
			break
		}

		// Model requested tool calls — add assistant message with tool calls.
		messages = append(messages, llm.Message{
			Role:      "assistant",
			Content:   contentBuf.String(),
			ToolCalls: toolCalls,
		})

		// Execute each tool and append results.
		for _, tc := range toolCalls {
			fmt.Fprintf(os.Stderr, "🔎 searching: %q\n", extractQuery(tc.Arguments))

			var result string
			if wsTool != nil {
				r, err := wsTool.Execute(ctx, tc.Arguments)
				if err != nil {
					r = fmt.Sprintf(`[search error: %v]`, err)
				}
				result = r
			} else {
				result = `[web_search tool not available]`
			}

			messages = append(messages, llm.Message{
				Role:       "tool",
				Content:    result,
				ToolCallID: tc.ID,
			})
		}
	}

	// Persist final assistant reply.
	assistantMsg := &session.Message{
		SessionID:        sess.ID,
		Role:             "assistant",
		Content:          finalReply.String(),
		PromptTokens:     totalUsage.PromptTokens,
		CompletionTokens: totalUsage.CompletionTokens,
	}
	if err := store.AppendMessage(ctx, assistantMsg); err != nil {
		fmt.Fprintf(os.Stderr, "warn: save assistant message: %v\n", err)
	}

	if totalUsage.TotalTokens > 0 {
		if err := store.AddTokens(ctx, sess.ID, totalUsage.PromptTokens, totalUsage.CompletionTokens); err != nil {
			fmt.Fprintf(os.Stderr, "warn: update token totals: %v\n", err)
		}
		fmt.Fprintf(os.Stderr, "used %d prompt + %d completion = %d tokens  [session: %s]\n",
			totalUsage.PromptTokens, totalUsage.CompletionTokens, totalUsage.TotalTokens, sess.ID)
	}

	return nil
}

// ─── --ping ─────────────────────────────────────────────────────────────────

func runPing(cfg *config.Config) error {
	if cfg.Gateway.BaseURL == "" {
		return fmt.Errorf("gateway.base_url is not set — run 'caesar --init' to scaffold a config")
	}
	if cfg.Gateway.APIKey == "" {
		return fmt.Errorf("gateway.api_key / SALAD_API_KEY is not set")
	}

	registry := agent.NewRegistry(cfg)
	ag, ok := registry.Get(cfg.DefaultAgent)
	if !ok {
		return fmt.Errorf("default agent %q not found", cfg.DefaultAgent)
	}

	fmt.Fprintf(os.Stderr, "pinging %s via %s ...\n", ag.Model, cfg.Gateway.BaseURL)

	client := llm.New(cfg.Gateway.BaseURL, cfg.Gateway.AuthHeader, cfg.Gateway.APIKey)
	ch := client.Chat(context.Background(), ag.Model, []llm.Message{
		{Role: "user", Content: "Say exactly: pong"},
	}, nil)

	var usage *llm.Usage
	for ev := range ch {
		if ev.Err != nil {
			return fmt.Errorf("stream: %w", ev.Err)
		}
		if ev.Usage != nil {
			usage = ev.Usage
			continue
		}
		fmt.Print(ev.Delta)
	}
	fmt.Println()

	if usage != nil {
		fmt.Fprintf(os.Stderr, "used %d prompt + %d completion = %d tokens\n",
			usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens)
	}
	return nil
}

// ─── --search-test ──────────────────────────────────────────────────────────

func runSearchTest(ctx context.Context, cfg *config.Config, query string) error {
	if cfg.Search.APIKey == "" {
		return fmt.Errorf("search.api_key / TAVILY_API_KEY is not set")
	}

	var provider search.Provider
	switch cfg.Search.Provider {
	case "tavily", "":
		provider = search.NewTavily(cfg.Search.APIKey)
	default:
		return fmt.Errorf("unsupported search provider %q", cfg.Search.Provider)
	}

	maxResults := cfg.Search.MaxResults
	if maxResults <= 0 {
		maxResults = 5
	}

	fmt.Fprintf(os.Stderr, "searching %q via %s ...\n", query, cfg.Search.Provider)

	results, err := provider.Search(ctx, query, maxResults)
	if err != nil {
		return fmt.Errorf("search: %w", err)
	}

	for i, r := range results {
		fmt.Printf("%d. %s\n   %s\n", i+1, r.Title, r.URL)
		if r.PublishedDate != "" {
			fmt.Printf("   Published: %s\n", r.PublishedDate)
		}
		if r.Snippet != "" {
			snippet := r.Snippet
			if len(snippet) > 200 {
				snippet = snippet[:200] + "..."
			}
			fmt.Printf("   %s\n", snippet)
		}
		fmt.Println()
	}
	return nil
}

// ─── --init ─────────────────────────────────────────────────────────────────

func runInit(cfg *config.Config, explicitPath string, nonInteractive bool) error {
	path := explicitPath
	if path == "" {
		path = config.DefaultConfigFilePath()
	}

	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("config already exists at %s — remove it first to reinitialise", path)
	}

	interactive := !nonInteractive &&
		term.IsTerminal(int(os.Stdin.Fd())) &&
		term.IsTerminal(int(os.Stdout.Fd()))

	if interactive {
		if err := runInitWizard(cfg, path); err != nil {
			return err
		}
	}
	return writeConfig(cfg, path, !interactive)
}

func writeConfig(cfg *config.Config, path string, printGuidance bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := toml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	if printGuidance {
		fmt.Printf("config written to %s\n", path)
		fmt.Println("Set SALAD_API_KEY (and optionally TAVILY_API_KEY), then run: caesar <prompt>")
		return nil
	}

	fmt.Println()
	fmt.Printf("Wrote %s\n", path)
	fmt.Println("Try it:")
	fmt.Println("  caesar               # launch the TUI")
	fmt.Println(`  caesar "what is …"   # one-shot answer`)
	return nil
}

// runInitWizard mutates cfg in place with answers from an interactive prompt.
// It does not write the file; the caller does that via writeConfig.
func runInitWizard(cfg *config.Config, path string) error {
	in := bufio.NewReader(os.Stdin)

	fmt.Println("Caesar setup")
	fmt.Println("────────────")
	fmt.Printf("Config will be written to: %s\n", path)
	fmt.Println()

	if err := promptSaladKey(in, cfg); err != nil {
		return err
	}
	fmt.Println()
	if err := promptTavilyKey(in, cfg); err != nil {
		return err
	}
	fmt.Println()

	// Run a connectivity check only when we have a real key, not a placeholder.
	if cfg.Gateway.APIKey != "" && !strings.HasPrefix(cfg.Gateway.APIKey, "${") {
		fmt.Print("Testing gateway connection… ")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := pingGateway(ctx, cfg)
		cancel()
		if err != nil {
			fmt.Printf("✗ (%v)\n", err)
			fmt.Println("Saving config anyway. Re-test later with: caesar --ping")
		} else {
			fmt.Println("✓")
		}
	}
	return nil
}

func promptSaladKey(in *bufio.Reader, cfg *config.Config) error {
	env := os.Getenv("SALAD_API_KEY")
	if env != "" {
		fmt.Println("Detected $SALAD_API_KEY in your environment.")
		fmt.Print("[Y] use it · [k] paste a different key · [e] keep ${SALAD_API_KEY} reference: ")
		choice, err := readLine(in)
		if err != nil {
			return err
		}
		switch strings.ToLower(choice) {
		case "", "y":
			cfg.Gateway.APIKey = env
		case "e":
			cfg.Gateway.APIKey = "${SALAD_API_KEY}"
		case "k":
			fmt.Print("Paste SaladCloud API key: ")
			k, err := readLine(in)
			if err != nil {
				return err
			}
			cfg.Gateway.APIKey = k
		default:
			cfg.Gateway.APIKey = env
		}
		return nil
	}

	fmt.Println("SaladCloud API key — get one at https://portal.salad.com/api-keys")
	fmt.Print("Paste key, or press Enter to keep ${SALAD_API_KEY} placeholder: ")
	k, err := readLine(in)
	if err != nil {
		return err
	}
	if k == "" {
		cfg.Gateway.APIKey = "${SALAD_API_KEY}"
	} else {
		cfg.Gateway.APIKey = k
	}
	return nil
}

func promptTavilyKey(in *bufio.Reader, cfg *config.Config) error {
	env := os.Getenv("TAVILY_API_KEY")
	if env != "" {
		fmt.Println("Detected $TAVILY_API_KEY (web search).")
		fmt.Print("[Y] use it · [n] disable search · [e] keep ${TAVILY_API_KEY} reference: ")
		choice, err := readLine(in)
		if err != nil {
			return err
		}
		switch strings.ToLower(choice) {
		case "", "y":
			cfg.Search.APIKey = env
		case "e":
			cfg.Search.APIKey = "${TAVILY_API_KEY}"
		case "n":
			cfg.Search.APIKey = ""
			cfg.Search.EnabledDefault = false
		default:
			cfg.Search.APIKey = env
		}
		return nil
	}

	fmt.Println("Tavily API key for web search (optional) — get one at https://tavily.com")
	fmt.Print("Paste key, type 'skip' to disable search, or Enter for ${TAVILY_API_KEY} placeholder: ")
	k, err := readLine(in)
	if err != nil {
		return err
	}
	switch {
	case strings.EqualFold(k, "skip"):
		cfg.Search.APIKey = ""
		cfg.Search.EnabledDefault = false
	case k == "":
		cfg.Search.APIKey = "${TAVILY_API_KEY}"
	default:
		cfg.Search.APIKey = k
	}
	return nil
}

func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// pingGateway sends a short non-streaming-friendly probe to the configured
// model and returns the first error encountered, or nil on success.
func pingGateway(ctx context.Context, cfg *config.Config) error {
	registry := agent.NewRegistry(cfg)
	ag, ok := registry.Get(cfg.DefaultAgent)
	if !ok {
		return fmt.Errorf("default agent %q not found", cfg.DefaultAgent)
	}
	client := llm.New(cfg.Gateway.BaseURL, cfg.Gateway.AuthHeader, cfg.Gateway.APIKey)
	ch := client.Chat(ctx, ag.Model, []llm.Message{
		{Role: "user", Content: "ping"},
	}, nil)
	for ev := range ch {
		if ev.Err != nil {
			return ev.Err
		}
	}
	return nil
}

// ─── helpers ────────────────────────────────────────────────────────────────

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// extractQuery pulls the "query" field from a web_search JSON arguments string.
func extractQuery(args string) string {
	var a struct {
		Query string `json:"query"`
	}
	_ = json.Unmarshal([]byte(args), &a)
	return a.Query
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("caesar %s\n", version)
		},
	}
}
