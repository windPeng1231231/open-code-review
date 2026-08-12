package template

import "testing"

func TestRender(t *testing.T) {
	conv := &LlmConversation{Messages: []ChatMessage{
		{Role: "system", Content: "rule: {{system_rule}}"},
		{Role: "user", Content: "path {{path}}\ndiff {{diff}}"},
	}}

	msgs := conv.Render(map[string]string{
		"{{system_rule}}": "be terse",
		"{{path}}":        "a/b.go",
		"{{diff}}":        "+x",
	})

	if len(msgs) != 2 {
		t.Fatalf("Render() returned %d messages, want 2", len(msgs))
	}
	if got, want := msgs[0].ExtractText(), "rule: be terse"; got != want {
		t.Errorf("system message = %q, want %q", got, want)
	}
	if got, want := msgs[1].ExtractText(), "path a/b.go\ndiff +x"; got != want {
		t.Errorf("user message = %q, want %q", got, want)
	}
	if msgs[1].Role != "user" {
		t.Errorf("role = %q, want user", msgs[1].Role)
	}
}

func TestRenderDoesNotExpandSubstitutedValues(t *testing.T) {
	conv := &LlmConversation{Messages: []ChatMessage{
		{Role: "user", Content: "{{diff}}"},
	}}

	msgs := conv.Render(map[string]string{
		"{{diff}}":      "literal {{path}} inside diff",
		"{{path}}":      "a/b.go",
		"{{unrelated}}": "x",
	})

	if got, want := msgs[0].ExtractText(), "literal {{path}} inside diff"; got != want {
		t.Errorf("Render() = %q, want %q", got, want)
	}
}

func TestMapContent(t *testing.T) {
	conv := &LlmConversation{Timeout: 7, Messages: []ChatMessage{
		{Role: "user", Content: "keep {{x}}"},
	}}

	stripped := conv.MapContent(func(s string) string { return "" })

	if stripped.Timeout != 7 {
		t.Errorf("MapContent() dropped Timeout: %d", stripped.Timeout)
	}
	if stripped.Messages[0].Content != "" {
		t.Errorf("MapContent() did not apply fn: %q", stripped.Messages[0].Content)
	}
	if conv.Messages[0].Content != "keep {{x}}" {
		t.Errorf("MapContent() mutated the receiver: %q", conv.Messages[0].Content)
	}
}
