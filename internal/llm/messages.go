package llm

import (
	"fmt"
	"strings"
)

// CopyMessages returns a copy of msgs whose ToolCalls slices are independent
// of the originals, so later mutations of either slice cannot corrupt the
// other.
func CopyMessages(msgs []Message) []Message {
	out := make([]Message, len(msgs))
	for i, m := range msgs {
		out[i] = Message{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
			ToolCalls:  append([]ToolCall(nil), m.ToolCalls...),
		}
	}
	return out
}

// CountMessagesTokens returns the rough token count of msgs by summing the
// per-message text token count.
func CountMessagesTokens(msgs []Message) int {
	var total int
	for _, m := range msgs {
		total += CountTokens(m.ExtractText())
	}
	return total
}

// StripMarkdownFences removes ```json and ``` wrappers that some models add
// around structured outputs.
func StripMarkdownFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		} else {
			s = strings.TrimPrefix(s, "```json")
			s = strings.TrimPrefix(s, "```")
		}
	}
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "```") {
		s = strings.TrimSuffix(s, "```")
		s = strings.TrimSpace(s)
	}
	return s
}

// MessagesToXML serializes msgs into the <message><content> form expected by
// prompt templates that embed a conversation transcript.
func MessagesToXML(msgs []Message) string {
	var sb strings.Builder
	for i, m := range msgs {
		sb.WriteString(fmt.Sprintf("<message id=\"%d\" role=\"%s\">\n", i, m.Role))
		sb.WriteString("    <content>\n")
		sb.WriteString(fmt.Sprintf("      %s\n", m.ExtractText()))
		sb.WriteString("    </content>\n")
		sb.WriteString("</message>")
		if i < len(msgs)-1 {
			sb.WriteString("\n")
		}
	}
	return sb.String()
}
