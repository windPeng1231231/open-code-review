package telemetry

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/open-code-review/open-code-review/internal/stdout"
)

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{0, "0s"},
		{1500 * time.Microsecond, "2ms"},
		{2 * time.Second, "2s"},
		{90 * time.Second, "1m30s"},
	}
	for _, c := range cases {
		if got := FormatDuration(c.in); got != c.want {
			t.Errorf("FormatDuration(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSummarizeArgs(t *testing.T) {
	if got := summarizeArgs(nil); got != "" {
		t.Errorf("summarizeArgs(nil) = %q, want empty", got)
	}
	if got := summarizeArgs(map[string]any{"path": "a/b.go"}); got != `"a/b.go"` {
		t.Errorf("path summary = %q, want %q", got, `"a/b.go"`)
	}
	if got := summarizeArgs(map[string]any{"query": "func main"}); got != `"func main"` {
		t.Errorf("query summary = %q, want %q", got, `"func main"`)
	}
	if got := summarizeArgs(map[string]any{"start_line": 12}); got != "start_line=12" {
		t.Errorf("generic summary = %q, want %q", got, "start_line=12")
	}
	long := map[string]any{"blob": string(make([]byte, 100))}
	if got := summarizeArgs(long); got != "" {
		t.Errorf("over-long value summary = %q, want empty", got)
	}
}

func TestPrintHelpersDoNotPanicWhenQuiet(t *testing.T) {
	defer stdout.Quiet()()

	PrintTraceSummary(2, 3, 10, 5, 15, 4, 1, 3*time.Second)
	PrintTraceSummary(1, 0, 0, 0, 0, 0, 0, time.Second)
	PrintToolCallStarted("file_read", map[string]any{"path": "a.go"})
	PrintToolCallStarted("task_done", nil)
	PrintToolCallFinished("file_read", 12*time.Millisecond)
}

func TestEventHelpersAreNoOpsWhenDisabled(t *testing.T) {
	if IsEnabled() {
		t.Skip("telemetry initialized by another test")
	}
	ctx := context.Background()

	// None of these should panic or emit spans while telemetry is disabled.
	Event(ctx, "test.event", attribute.String("k", "v"))
	Event(nil, "test.event")
	Eventf(ctx, "test.event", "message")
	ErrorEvent(ctx, "test.error", errors.New("boom"))
	ErrorEvent(ctx, "test.error", nil)
	PhaseEvent(ctx, "review", "a.go", time.Second, nil)
	PhaseEvent(ctx, "review", "a.go", time.Second, errors.New("boom"))

	if ContentLogging() {
		t.Error("ContentLogging() = true, want false while telemetry is disabled")
	}
}
