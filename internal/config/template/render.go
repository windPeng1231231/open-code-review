package template

import (
	"strings"

	"github.com/open-code-review/open-code-review/internal/llm"
)

// Render substitutes vars into every message of the conversation and returns
// the result as LLM text messages. Keys are the literal placeholder tokens as
// they appear in the prompt (e.g. "{{diff}}"). Substitution is single-pass, so
// placeholder-looking text inside a substituted value is never re-expanded.
func (c *LlmConversation) Render(vars map[string]string) []llm.Message {
	if c == nil {
		return nil
	}
	replacer := newReplacer(vars)
	msgs := make([]llm.Message, 0, len(c.Messages))
	for _, m := range c.Messages {
		content := m.Content
		if replacer != nil {
			content = replacer.Replace(content)
		}
		msgs = append(msgs, llm.NewTextMessage(m.Role, content))
	}
	return msgs
}

// MapContent returns a copy of the conversation with fn applied to every
// message content, leaving the receiver untouched.
func (c *LlmConversation) MapContent(fn func(string) string) *LlmConversation {
	if c == nil {
		return nil
	}
	out := &LlmConversation{Timeout: c.Timeout, Messages: make([]ChatMessage, len(c.Messages))}
	for i, m := range c.Messages {
		out.Messages[i] = ChatMessage{Role: m.Role, Content: fn(m.Content)}
	}
	return out
}

func newReplacer(vars map[string]string) *strings.Replacer {
	if len(vars) == 0 {
		return nil
	}
	pairs := make([]string, 0, len(vars)*2)
	for placeholder, value := range vars {
		pairs = append(pairs, placeholder, value)
	}
	return strings.NewReplacer(pairs...)
}
