package llm

import tiktoken "github.com/pkoukk/tiktoken-go"

// CountTokens estimates the token count for a list of messages using the
// cl100k_base encoding. This underestimates for Qwen models; treat it as a
// floor. Use actual API usage fields for authoritative counts.
func CountTokens(_ string, messages []Message) int {
	enc, err := tiktoken.GetEncoding("cl100k_base")
	if err != nil {
		return 0
	}

	total := 0
	for _, m := range messages {
		total += 4 // per-message overhead: role, separators
		total += len(enc.Encode(m.Role, nil, nil))
		total += len(enc.Encode(m.Content, nil, nil))
	}
	total += 2 // reply priming tokens
	return total
}
