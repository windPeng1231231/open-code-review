package llmloop

import (
	"context"
	"fmt"
	"time"

	"github.com/open-code-review/open-code-review/internal/llm"
	"github.com/open-code-review/open-code-review/internal/session"
	"github.com/open-code-review/open-code-review/internal/stdout"
)

// TaskCall describes a one-shot (no tool-use) LLM task such as PLAN_TASK,
// REVIEW_FILTER_TASK, DEDUP_TASK or PROJECT_SUMMARY_TASK.
type TaskCall struct {
	// Type is the session task type the request/response is recorded under.
	Type session.TaskType
	// PathKey is the file-session key; scan-wide tasks use a synthetic key.
	PathKey string
	// Messages is the fully rendered conversation to send.
	Messages []llm.Message
	// Timeout, when > 0, bounds the call to that many seconds.
	Timeout int
}

// RunTask issues a single completion request, records it on the session
// history under call.PathKey and folds the reported token usage into the
// runner's aggregate counters.
func (r *Runner) RunTask(ctx context.Context, call TaskCall) (*llm.ChatResponse, error) {
	if call.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(call.Timeout)*time.Second)
		defer cancel()
	}

	fs := r.deps.Session.GetOrCreateFileSession(call.PathKey)
	rec := fs.AppendTaskRecord(call.Type, call.Messages)
	startTime := time.Now()

	resp, err := r.deps.LLMClient.CompletionsWithCtx(ctx, llm.ChatRequest{
		Model:     r.deps.Model,
		Messages:  call.Messages,
		MaxTokens: r.deps.Template.MaxTokens,
	})
	if err != nil {
		rec.SetError(err, time.Since(startTime))
		return nil, err
	}
	rec.SetResponse(resp, time.Since(startTime))
	r.RecordUsage(resp.Usage)
	return resp, nil
}

// FilterByTokenBudget drops items whose content alone consumes more than 80%
// of maxTokens, reporting each skipped item by name. Used by both the diff
// review and full-scan pipelines to pre-filter oversized inputs.
func FilterByTokenBudget[T any](items []T, maxTokens int, name func(T) string, content func(T) string) []T {
	limit := maxTokens * 4 / 5
	if limit <= 0 {
		return items
	}
	var kept []T
	skipped := 0
	for _, it := range items {
		tokens := llm.CountTokens(content(it))
		if tokens > limit {
			fmt.Fprintf(stdout.Writer(), "[ocr] Skipping %s (~%d tokens exceeds 80%% of max_tokens(%d))\n",
				name(it), tokens, maxTokens)
			skipped++
			continue
		}
		kept = append(kept, it)
	}
	if skipped > 0 {
		fmt.Fprintf(stdout.Writer(), "[ocr] Pre-filtered %d file(s) exceeding 80%% of max_tokens\n", skipped)
	}
	return kept
}
