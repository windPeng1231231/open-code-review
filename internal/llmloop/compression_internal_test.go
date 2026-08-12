package llmloop

import (
	"strings"
	"testing"

	"github.com/open-code-review/open-code-review/internal/llm"
)

func msg(role, text string) llm.Message { return llm.NewTextMessage(role, text) }

func TestCountMessagesTokens(t *testing.T) {
	if got := CountMessagesTokens(nil); got != 0 {
		t.Errorf("CountMessagesTokens(nil) = %d, want 0", got)
	}
	if got := CountMessagesTokens([]llm.Message{msg("user", "")}); got != 0 {
		t.Errorf("empty content = %d tokens, want 0", got)
	}

	one := CountMessagesTokens([]llm.Message{msg("user", "hello world")})
	if one <= 0 {
		t.Fatalf("non-empty message counted %d tokens, want > 0", one)
	}
	two := CountMessagesTokens([]llm.Message{msg("user", "hello world"), msg("assistant", "hello world")})
	if two != 2*one {
		t.Errorf("two identical messages = %d tokens, want %d", two, 2*one)
	}
}

func TestGroupIntoRounds(t *testing.T) {
	messages := []llm.Message{
		msg("system", "sys"),
		msg("user", "prompt"),
		msg("assistant", "a1"),
		msg("tool", "t1"),
		msg("tool", "t2"),
		msg("assistant", "a2"),
		msg("user", "noise"),
		msg("assistant", "a3"),
		msg("tool", "t3"),
	}

	rounds := groupIntoRounds(messages, 2)
	if len(rounds) != 3 {
		t.Fatalf("got %d rounds, want 3: %+v", len(rounds), rounds)
	}
	if rounds[0].assistantIdx != 2 || len(rounds[0].toolIdxs) != 2 {
		t.Errorf("round 0 = %+v, want assistantIdx 2 with 2 tool results", rounds[0])
	}
	if rounds[1].assistantIdx != 5 || len(rounds[1].toolIdxs) != 0 {
		t.Errorf("round 1 = %+v, want assistantIdx 5 with no tool results", rounds[1])
	}
	if rounds[2].assistantIdx != 7 || len(rounds[2].toolIdxs) != 1 {
		t.Errorf("round 2 = %+v, want assistantIdx 7 with 1 tool result", rounds[2])
	}
}

func TestGroupIntoRoundsNoAssistantMessages(t *testing.T) {
	messages := []llm.Message{msg("system", "s"), msg("user", "u"), msg("user", "u2")}
	if rounds := groupIntoRounds(messages, 2); len(rounds) != 0 {
		t.Errorf("got %d rounds, want 0", len(rounds))
	}
}

func TestComputeActiveZoneSize(t *testing.T) {
	messages := []llm.Message{
		msg("system", "sys"),
		msg("user", "prompt"),
		msg("assistant", strings.Repeat("alpha ", 50)),
		msg("assistant", strings.Repeat("beta ", 50)),
	}
	rounds := groupIntoRounds(messages, 2)

	// Zero budget after reservation: nothing stays active.
	if got := computeActiveZoneSize(rounds, messages, 100, 1000); got != 0 {
		t.Errorf("exhausted budget: active zone = %d, want 0", got)
	}
	// Generous budget: all rounds stay active.
	if got := computeActiveZoneSize(rounds, messages, 100000, 0); got != len(rounds) {
		t.Errorf("large budget: active zone = %d, want %d", got, len(rounds))
	}
	// Budget for roughly one round: the most recent round is kept.
	oneRound := llm.CountTokens(messages[3].ExtractText())
	maxTokens := int(float64(oneRound+1) / tokenWarningThreshold)
	if got := computeActiveZoneSize(rounds, messages, maxTokens, 0); got != 1 {
		t.Errorf("tight budget: active zone = %d, want 1", got)
	}
}

func TestPartitionMessagesShortConversation(t *testing.T) {
	messages := []llm.Message{msg("system", "s"), msg("user", "u")}
	part := partitionMessages(messages, 1000, 0)
	if part.frozenEnd != 2 || part.compressEnd != len(messages) || part.activeCount != 0 {
		t.Errorf("partition = %+v, want frozenEnd 2, compressEnd %d, activeCount 0", part, len(messages))
	}
}

func TestPartitionMessagesNoRounds(t *testing.T) {
	messages := []llm.Message{msg("system", "s"), msg("user", "u"), msg("user", "u2")}
	part := partitionMessages(messages, 1000, 0)
	if len(part.rounds) != 0 || part.compressEnd != len(messages) {
		t.Errorf("partition = %+v, want no rounds and compressEnd %d", part, len(messages))
	}
}

func TestPartitionMessagesEverythingFits(t *testing.T) {
	messages := []llm.Message{
		msg("system", "s"), msg("user", "u"),
		msg("assistant", "a1"), msg("tool", "t1"),
		msg("assistant", "a2"),
	}
	part := partitionMessages(messages, 1_000_000, 0)
	if part.compressEnd != len(messages) || part.activeCount != 0 {
		t.Errorf("partition = %+v, want compressEnd %d and activeCount 0 (no compression)", part, len(messages))
	}
}

func TestPartitionMessagesSplitsZones(t *testing.T) {
	big := strings.Repeat("lorem ipsum ", 200)
	messages := []llm.Message{
		msg("system", "s"), msg("user", "u"),
		msg("assistant", big), msg("tool", big),
		msg("assistant", "recent"), msg("tool", "recent result"),
	}

	lastRound := llm.CountTokens("recent") + llm.CountTokens("recent result")
	maxTokens := int(float64(lastRound+1) / tokenWarningThreshold)

	part := partitionMessages(messages, maxTokens, 0)
	if part.frozenEnd != 2 {
		t.Errorf("frozenEnd = %d, want 2", part.frozenEnd)
	}
	if part.activeCount != 1 {
		t.Fatalf("activeCount = %d, want 1", part.activeCount)
	}
	// The first round (assistant + tool at idx 2,3) must fall in the compress zone.
	if part.compressEnd != 4 {
		t.Errorf("compressEnd = %d, want 4", part.compressEnd)
	}
}

func TestPartitionMessagesCompressEndWithoutToolResults(t *testing.T) {
	big := strings.Repeat("token ", 300)
	messages := []llm.Message{
		msg("system", "s"), msg("user", "u"),
		msg("assistant", big),
		msg("assistant", "recent"),
	}
	maxTokens := int(float64(llm.CountTokens("recent")+1) / tokenWarningThreshold)

	part := partitionMessages(messages, maxTokens, 0)
	if part.activeCount != 1 || part.compressEnd != 3 {
		t.Errorf("partition = %+v, want activeCount 1 and compressEnd 3", part)
	}
}

func TestStripMarkdownFences(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain text", "plain text"},
		{"```json\n{\"a\":1}\n```", "{\"a\":1}"},
		{"```\nbody\n```", "body"},
		{"  ```json\n{}\n```  ", "{}"},
		{"```json{}", "{}"},
		{"```{}", "{}"},
		{"no closing fence\n```", "no closing fence"},
		{"", ""},
	}
	for _, c := range cases {
		if got := StripMarkdownFences(c.in); got != c.want {
			t.Errorf("StripMarkdownFences(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestBuildMessageXML(t *testing.T) {
	if got := buildMessageXML(nil); got != "" {
		t.Errorf("buildMessageXML(nil) = %q, want empty", got)
	}

	got := buildMessageXML([]llm.Message{msg("assistant", "first"), msg("tool", "second")})
	want := "<message id=\"0\" role=\"assistant\">\n" +
		"    <content>\n      first\n    </content>\n" +
		"</message>\n" +
		"<message id=\"1\" role=\"tool\">\n" +
		"    <content>\n      second\n    </content>\n" +
		"</message>"
	if got != want {
		t.Errorf("buildMessageXML() =\n%q\nwant\n%q", got, want)
	}
}

func TestCopyMessagesIsIndependentSlice(t *testing.T) {
	orig := []llm.Message{msg("user", "a"), msg("assistant", "b")}
	cp := copyMessages(orig)
	if len(cp) != len(orig) {
		t.Fatalf("copy length = %d, want %d", len(cp), len(orig))
	}
	cp[0] = msg("user", "changed")
	if orig[0].ExtractText() != "a" {
		t.Errorf("original mutated through copy: %q", orig[0].ExtractText())
	}
}
