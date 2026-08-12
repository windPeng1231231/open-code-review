package testconnection

import (
	"strings"
	"testing"
)

func TestLoadDefault(t *testing.T) {
	conv, err := LoadDefault()
	if err != nil {
		t.Fatalf("LoadDefault: %v", err)
	}
	if conv == nil {
		t.Fatal("LoadDefault returned nil conversation")
	}
	if len(conv.Messages) == 0 {
		t.Fatal("embedded task.json has no messages")
	}
	for i, m := range conv.Messages {
		if m.Role == "" {
			t.Errorf("message %d has empty role", i)
		}
		if m.Content == "" {
			t.Errorf("message %d has empty content", i)
		}
	}
}

func TestResolveLang(t *testing.T) {
	if got := resolveLang(""); got != "English" {
		t.Errorf("resolveLang(\"\") = %q, want %q", got, "English")
	}
	if got := resolveLang("中文"); got != "中文" {
		t.Errorf("resolveLang(%q) = %q, want unchanged", "中文", got)
	}
}

func TestApplyLanguageOnlyTouchesSystemMessages(t *testing.T) {
	c := &LlmConversation{Messages: []ChatMessage{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "hi"},
		{Role: "system", Content: "sys2"},
	}}

	c.ApplyLanguage("日本語")

	if want := "sys\n\nAlways respond in 日本語."; c.Messages[0].Content != want {
		t.Errorf("system message = %q, want %q", c.Messages[0].Content, want)
	}
	if c.Messages[1].Content != "hi" {
		t.Errorf("user message = %q, want unchanged", c.Messages[1].Content)
	}
	if !strings.HasSuffix(c.Messages[2].Content, "Always respond in 日本語.") {
		t.Errorf("second system message = %q, want language directive", c.Messages[2].Content)
	}
}

func TestApplyLanguageEmptyDefaultsToEnglish(t *testing.T) {
	c := &LlmConversation{Messages: []ChatMessage{{Role: "system", Content: "sys"}}}
	c.ApplyLanguage("")
	if !strings.HasSuffix(c.Messages[0].Content, "Always respond in English.") {
		t.Errorf("content = %q, want English directive", c.Messages[0].Content)
	}
}

func TestApplyLanguageNoMessages(t *testing.T) {
	c := &LlmConversation{}
	c.ApplyLanguage("English") // must not panic
	if len(c.Messages) != 0 {
		t.Errorf("messages = %v, want none", c.Messages)
	}
}
