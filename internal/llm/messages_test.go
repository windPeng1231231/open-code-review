package llm

import (
	"strings"
	"testing"
)

func TestStripMarkdownFences(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no fences",
			input: `["c-0","c-2"]`,
			want:  `["c-0","c-2"]`,
		},
		{
			name:  "json fenced block",
			input: "```json\n[\"c-0\"]\n```",
			want:  `["c-0"]`,
		},
		{
			name:  "plain fenced block",
			input: "```\nhello\n```",
			want:  "hello",
		},
		{
			name:  "surrounding whitespace",
			input: "  \n```json\ncontent\n```\n  ",
			want:  "content",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "only opening fence no newline",
			input: "```json{}```",
			want:  "{}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := StripMarkdownFences(tt.input)
			if got != tt.want {
				t.Errorf("StripMarkdownFences() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMessagesToXML(t *testing.T) {
	msgs := []Message{
		NewTextMessage("user", "hello"),
		NewTextMessage("assistant", "world"),
	}

	got := MessagesToXML(msgs)

	if !strings.Contains(got, `<message id="0" role="user">`) {
		t.Errorf("missing user message tag in output:\n%s", got)
	}
	if !strings.Contains(got, `<message id="1" role="assistant">`) {
		t.Errorf("missing assistant message tag in output:\n%s", got)
	}
	if !strings.Contains(got, "hello") || !strings.Contains(got, "world") {
		t.Errorf("missing message content in output:\n%s", got)
	}
}

func TestCopyMessages(t *testing.T) {
	orig := []Message{
		NewTextMessage("user", "a"),
		{Role: "assistant", Content: "b", ToolCalls: []ToolCall{{ID: "t1"}}},
	}

	cp := CopyMessages(orig)

	if len(cp) != len(orig) {
		t.Fatalf("CopyMessages length = %d, want %d", len(cp), len(orig))
	}

	cp = append(cp, NewTextMessage("user", "c"))
	if len(orig) != 2 {
		t.Error("CopyMessages: appending to copy modified original slice")
	}

	cp[1].ToolCalls[0].ID = "mutated"
	if orig[1].ToolCalls[0].ID != "t1" {
		t.Error("CopyMessages: mutating copied ToolCalls modified the original")
	}
}

func TestCountMessagesTokens(t *testing.T) {
	msgs := []Message{
		NewTextMessage("user", "hello world"),
	}

	count := CountMessagesTokens(msgs)
	if count <= 0 {
		t.Errorf("CountMessagesTokens() = %d, want > 0", count)
	}

	empty := CountMessagesTokens(nil)
	if empty != 0 {
		t.Errorf("CountMessagesTokens(nil) = %d, want 0", empty)
	}
}
