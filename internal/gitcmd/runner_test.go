package gitcmd

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNewWithBinaryDefaults(t *testing.T) {
	r := NewWithBinary("", 0)
	if r.Binary() != "git" {
		t.Errorf("Binary() = %q, want %q", r.Binary(), "git")
	}
	if cap(r.sem) != defaultMaxConcurrent {
		t.Errorf("semaphore cap = %d, want %d", cap(r.sem), defaultMaxConcurrent)
	}

	svn := NewWithBinary("svn", 3)
	if svn.Binary() != "svn" {
		t.Errorf("Binary() = %q, want %q", svn.Binary(), "svn")
	}
	if cap(svn.sem) != 3 {
		t.Errorf("semaphore cap = %d, want 3", cap(svn.sem))
	}

	if got := New(2).Binary(); got != "git" {
		t.Errorf("New().Binary() = %q, want %q", got, "git")
	}
}

func TestZeroValueRunnerIsNotUsable(t *testing.T) {
	var r Runner
	if r.Binary() != "git" {
		t.Errorf("Binary() = %q, want %q", r.Binary(), "git")
	}
	if _, err := r.Run(context.Background(), t.TempDir(), "status"); err == nil {
		t.Fatal("Run on zero-value Runner: expected error")
	}
	if _, err := r.Output(context.Background(), t.TempDir(), "status"); err == nil {
		t.Fatal("Output on zero-value Runner: expected error")
	}
	if _, _, err := r.RunSplit(context.Background(), t.TempDir(), "status"); err == nil {
		t.Fatal("RunSplit on zero-value Runner: expected error")
	}
	err := r.Stream(context.Background(), t.TempDir(), func(io.Reader) error { return nil }, "status")
	if err == nil {
		t.Fatal("Stream on zero-value Runner: expected error")
	}
}

func TestRunCombinesStdoutAndStderr(t *testing.T) {
	r := NewWithBinary("sh", 1)
	out, err := r.Run(context.Background(), t.TempDir(), "-c", "echo out; echo err 1>&2")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "out") || !strings.Contains(out, "err") {
		t.Errorf("combined output = %q, want both streams", out)
	}
}

func TestRunReturnsExitError(t *testing.T) {
	r := NewWithBinary("sh", 1)
	out, err := r.Run(context.Background(), t.TempDir(), "-c", "echo boom 1>&2; exit 3")
	if err == nil {
		t.Fatal("expected error for non-zero exit")
	}
	if !strings.Contains(out, "boom") {
		t.Errorf("output = %q, want stderr content", out)
	}
}

func TestOutputReturnsStdoutOnly(t *testing.T) {
	r := NewWithBinary("sh", 1)
	out, err := r.Output(context.Background(), t.TempDir(), "-c", "echo out; echo err 1>&2")
	if err != nil {
		t.Fatalf("Output: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != "out" {
		t.Errorf("stdout = %q, want %q", got, "out")
	}
}

func TestRunSplitSeparatesStreamsAndUsesRepoDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "marker.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	r := NewWithBinary("sh", 1)
	stdout, stderr, err := r.RunSplit(context.Background(), dir, "-c", "ls; echo warn 1>&2")
	if err != nil {
		t.Fatalf("RunSplit: %v", err)
	}
	if !strings.Contains(stdout, "marker.txt") {
		t.Errorf("stdout = %q, want listing of repoDir", stdout)
	}
	if strings.TrimSpace(stderr) != "warn" {
		t.Errorf("stderr = %q, want %q", stderr, "warn")
	}
}

func TestStreamReadsStdout(t *testing.T) {
	r := NewWithBinary("sh", 1)
	var got string
	err := r.Stream(context.Background(), t.TempDir(), func(stdout io.Reader) error {
		b, readErr := io.ReadAll(stdout)
		got = string(b)
		return readErr
	}, "-c", "echo streamed")
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if strings.TrimSpace(got) != "streamed" {
		t.Errorf("streamed output = %q, want %q", got, "streamed")
	}
}

func TestStreamPropagatesConsumeError(t *testing.T) {
	r := NewWithBinary("sh", 1)
	sentinel := errors.New("consume failed")
	err := r.Stream(context.Background(), t.TempDir(), func(io.Reader) error {
		return sentinel
	}, "-c", "echo hi")
	if !errors.Is(err, sentinel) {
		t.Fatalf("Stream error = %v, want %v", err, sentinel)
	}
}

func TestStreamWrapsStderrOnFailure(t *testing.T) {
	r := NewWithBinary("sh", 1)
	err := r.Stream(context.Background(), t.TempDir(), func(stdout io.Reader) error {
		_, readErr := io.ReadAll(stdout)
		return readErr
	}, "-c", "echo bad 1>&2; exit 4")
	if err == nil {
		t.Fatal("expected error for non-zero exit")
	}
	if !strings.Contains(err.Error(), "bad") {
		t.Errorf("error = %v, want stderr content included", err)
	}
}

func TestAcquireHonorsCancelledContext(t *testing.T) {
	r := NewWithBinary("sh", 1)
	// Occupy the only semaphore slot.
	if err := r.acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer r.release()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := r.Run(ctx, t.TempDir(), "-c", "true"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run error = %v, want context.DeadlineExceeded", err)
	}
}

func TestRunnerReleasesSemaphoreAfterConcurrentRuns(t *testing.T) {
	const limit = 2
	r := NewWithBinary("sh", limit)
	dir := t.TempDir()

	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if _, err := r.Run(context.Background(), dir, "-c", "true"); err != nil {
				t.Errorf("Run: %v", err)
			}
		})
	}
	wg.Wait()

	if len(r.sem) != 0 {
		t.Errorf("semaphore not fully released: len = %d, want 0", len(r.sem))
	}
	// A fresh acquire must succeed immediately once all slots are freed.
	for range limit {
		if err := r.acquire(context.Background()); err != nil {
			t.Fatalf("acquire after drain: %v", err)
		}
	}
}
