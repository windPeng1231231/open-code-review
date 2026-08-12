package llmloop

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/open-code-review/open-code-review/internal/model"
	"github.com/open-code-review/open-code-review/internal/stdout"
)

func TestNewCommentWorkerPoolDefaultsConcurrency(t *testing.T) {
	if got := cap(NewCommentWorkerPool(0).semaphore); got != 8 {
		t.Errorf("default concurrency = %d, want 8", got)
	}
	if got := cap(NewCommentWorkerPool(-3).semaphore); got != 8 {
		t.Errorf("negative concurrency = %d, want 8", got)
	}
	if got := cap(NewCommentWorkerPool(2).semaphore); got != 2 {
		t.Errorf("concurrency = %d, want 2", got)
	}
}

func TestCommentWorkerPoolAwaitWithoutWork(t *testing.T) {
	if got := NewCommentWorkerPool(2).Await(); len(got) != 0 {
		t.Errorf("Await() = %v, want no comments", got)
	}
}

func TestCommentWorkerPoolAggregatesResults(t *testing.T) {
	pool := NewCommentWorkerPool(3)
	const jobs = 5
	for i := range jobs {
		pool.Submit(func() ([]model.LlmComment, error) {
			return []model.LlmComment{{Path: fmt.Sprintf("f%d.go", i)}}, nil
		})
	}

	got := pool.Await()
	if len(got) != jobs {
		t.Fatalf("got %d comments, want %d", len(got), jobs)
	}
	seen := make(map[string]bool, jobs)
	for _, c := range got {
		seen[c.Path] = true
	}
	for i := range jobs {
		if path := fmt.Sprintf("f%d.go", i); !seen[path] {
			t.Errorf("missing comment for %q", path)
		}
	}
}

func TestCommentWorkerPoolSkipsFailedJobs(t *testing.T) {
	defer stdout.Quiet()()

	pool := NewCommentWorkerPool(2)
	var calls atomic.Int32
	pool.Submit(func() ([]model.LlmComment, error) {
		calls.Add(1)
		return nil, errors.New("post-step failed")
	})
	pool.Submit(func() ([]model.LlmComment, error) {
		calls.Add(1)
		return []model.LlmComment{{Path: "ok.go"}}, nil
	})

	got := pool.Await()
	if calls.Load() != 2 {
		t.Errorf("jobs run = %d, want 2", calls.Load())
	}
	if len(got) != 1 || got[0].Path != "ok.go" {
		t.Errorf("Await() = %+v, want only the successful job's comment", got)
	}
}

func TestCommentWorkerPoolRespectsConcurrencyLimit(t *testing.T) {
	const limit = 2
	pool := NewCommentWorkerPool(limit)

	var inFlight, peak atomic.Int32
	release := make(chan struct{})
	for range 6 {
		pool.Submit(func() ([]model.LlmComment, error) {
			cur := inFlight.Add(1)
			for {
				old := peak.Load()
				if cur <= old || peak.CompareAndSwap(old, cur) {
					break
				}
			}
			<-release
			inFlight.Add(-1)
			return nil, nil
		})
	}
	close(release)
	pool.Await()

	if peak.Load() > limit {
		t.Errorf("peak concurrent jobs = %d, want <= %d", peak.Load(), limit)
	}
}
