package viewer

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeSession(t *testing.T, root, repo, sessionID string, lines ...string) string {
	t.Helper()
	dir := filepath.Join(root, repo)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, sessionID+".jsonl")
	body := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSessionsRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("home dir resolution differs on windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)

	got, err := SessionsRoot()
	if err != nil {
		t.Fatalf("SessionsRoot: %v", err)
	}
	if want := filepath.Join(home, ".opencodereview", "sessions"); got != want {
		t.Errorf("SessionsRoot() = %q, want %q", got, want)
	}
}

func TestDiscoverReposMissingRootIsEmpty(t *testing.T) {
	repos, err := DiscoverRepos(filepath.Join(t.TempDir(), "absent"))
	if err != nil {
		t.Fatalf("DiscoverRepos: %v", err)
	}
	if len(repos) != 0 {
		t.Errorf("repos = %+v, want none", repos)
	}
}

func TestDiscoverReposSkipsEmptyDirsAndFiles(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, "repo-a", "s1", `{"type":"session_start"}`)
	if err := os.MkdirAll(filepath.Join(root, "repo-empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "repo-b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "repo-b", "notes.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "stray.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	repos, err := DiscoverRepos(root)
	if err != nil {
		t.Fatalf("DiscoverRepos: %v", err)
	}
	if len(repos) != 1 {
		t.Fatalf("repos = %+v, want only repo-a", repos)
	}
	if repos[0].EncodedPath != "repo-a" || repos[0].SessionCount != 1 {
		t.Errorf("repo = %+v, want repo-a with 1 session", repos[0])
	}
	if repos[0].LastModified.IsZero() {
		t.Error("LastModified is zero, want the session file mtime")
	}
}

func TestDiscoverReposSortedByRecency(t *testing.T) {
	root := t.TempDir()
	oldPath := writeSession(t, root, "old-repo", "s1", `{"type":"session_start"}`)
	newPath := writeSession(t, root, "new-repo", "s1", `{"type":"session_start"}`)

	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(oldPath, past, past); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := os.Chtimes(newPath, now, now); err != nil {
		t.Fatal(err)
	}

	repos, err := DiscoverRepos(root)
	if err != nil {
		t.Fatalf("DiscoverRepos: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("repos = %+v, want 2", repos)
	}
	if repos[0].EncodedPath != "new-repo" {
		t.Errorf("first repo = %q, want %q", repos[0].EncodedPath, "new-repo")
	}
}

func TestListSessionsMissingRepoDir(t *testing.T) {
	if _, err := ListSessions(t.TempDir(), "absent"); err == nil {
		t.Fatal("expected error for missing repo dir")
	}
}

func TestListSessionsSummariesSortedAndFiltered(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, "repo", "older",
		`{"type":"session_start","timestamp":"2024-01-01T10:00:00Z","cwd":"/w","gitBranch":"main","model":"m1","reviewMode":"diff","diffFrom":"a","diffTo":"b","diffCommit":"c"}`,
		`{"type":"session_end","duration_seconds":12.5,"files_reviewed":["x.go","y.go"],"llm_failures":2}`,
	)
	writeSession(t, root, "repo", "newer",
		`{"type":"session_start","timestamp":"2024-06-01T10:00:00Z","model":"m2"}`,
	)
	if err := os.WriteFile(filepath.Join(root, "repo", "ignore.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	sessions, err := ListSessions(root, "repo")
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2", len(sessions))
	}
	if sessions[0].SessionID != "newer" {
		t.Errorf("first session = %q, want %q (newest first)", sessions[0].SessionID, "newer")
	}

	old := sessions[1]
	if old.CWD != "/w" || old.GitBranch != "main" || old.Model != "m1" || old.ReviewMode != "diff" {
		t.Errorf("session_start fields not parsed: %+v", old)
	}
	if old.DiffFrom != "a" || old.DiffTo != "b" || old.DiffCommit != "c" {
		t.Errorf("diff fields not parsed: %+v", old)
	}
	if old.DurationSec != 12.5 || old.LLMFailures != 2 {
		t.Errorf("session_end fields not parsed: %+v", old)
	}
	if old.FileCount != 2 || len(old.FilesReviewed) != 2 {
		t.Errorf("FilesReviewed = %v (count %d), want 2 entries", old.FilesReviewed, old.FileCount)
	}
}

func TestListSessionsIgnoresMalformedLines(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, "repo", "s1",
		`not json`,
		`{"type":"session_start","timestamp":"2024-01-01T10:00:00Z","model":"m1"}`,
		`{"type":"session_end","duration_seconds":1}`,
	)

	sessions, err := ListSessions(root, "repo")
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(sessions))
	}
	if sessions[0].Model != "m1" {
		t.Errorf("Model = %q, want %q", sessions[0].Model, "m1")
	}
}

func TestLoadSessionMissingFile(t *testing.T) {
	if _, err := LoadSession(t.TempDir(), "repo", "nope"); err == nil {
		t.Fatal("expected error for missing session file")
	}
}

func TestLoadSessionParsesRecords(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, "repo", "s1",
		`{"type":"session_start","timestamp":"2024-01-01T10:00:00Z","cwd":"/w","gitBranch":"dev","model":"m1","reviewMode":"diff","diffFrom":"a","diffTo":"b","diffCommit":"c"}`,
		`bogus line`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":1,"messages":[{"role":"user","content":"hi"}]}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","content":"resp","duration_ms":150,"model":"m1","usage":{"prompt_tokens":10,"completion_tokens":4,"cache_read_tokens":2,"cache_write_tokens":1},"tool_calls":[{"name":"file_read","arguments":"{}"},{"name":"task_done","arguments":"{}"}]}`,
		`{"type":"tool_call","filePath":"a.go","taskType":"main_task","result":"file body","ok":true,"duration_ms":5}`,
		`{"type":"llm_request","filePath":"b.go","taskType":"plan_task","request_no":1,"messages":[]}`,
		`{"type":"llm_error","filePath":"b.go","taskType":"plan_task","error":"boom","duration_ms":9}`,
		`{"type":"session_end","duration_seconds":30,"files_reviewed":["a.go","b.go"],"llm_failures":1}`,
	)

	vs, err := LoadSession(root, "repo", "s1")
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}
	if vs.Summary.SessionID != "s1" || vs.Summary.CWD != "/w" || vs.Summary.GitBranch != "dev" {
		t.Errorf("summary = %+v, want session_start fields", vs.Summary)
	}
	if vs.Summary.DiffFrom != "a" || vs.Summary.DiffTo != "b" || vs.Summary.DiffCommit != "c" || vs.Summary.ReviewMode != "diff" {
		t.Errorf("summary diff fields = %+v", vs.Summary)
	}
	if vs.Summary.DurationSec != 30 || vs.Summary.FileCount != 2 || vs.Summary.LLMFailures != 1 {
		t.Errorf("summary session_end fields = %+v", vs.Summary)
	}

	if len(vs.Files) != 2 {
		t.Fatalf("got %d file groups, want 2", len(vs.Files))
	}
	if vs.Files[0].FilePath != "a.go" || vs.Files[1].FilePath != "b.go" {
		t.Errorf("file groups not sorted by path: %q, %q", vs.Files[0].FilePath, vs.Files[1].FilePath)
	}

	cards := vs.Files[0].Tasks[MainTask]
	if len(cards) != 1 {
		t.Fatalf("got %d main_task cards, want 1", len(cards))
	}
	card := cards[0]
	if card.ResponseContent != "resp" || card.DurationMs != 150 || card.Model != "m1" || card.RequestNo != 1 {
		t.Errorf("card = %+v, want llm_response fields", card)
	}
	if card.PromptTokens != 10 || card.CompletionTokens != 4 || card.CacheReadTokens != 2 || card.CacheWriteTokens != 1 {
		t.Errorf("card tokens = %+v", card)
	}
	if len(card.ToolCalls) != 2 {
		t.Fatalf("got %d tool calls, want 2", len(card.ToolCalls))
	}
	// The pending (non task_done) tool call receives the tool_call record.
	if card.ToolCalls[0].Result != "file body" || !card.ToolCalls[0].Ok || card.ToolCalls[0].DurationMs != 5 {
		t.Errorf("tool call 0 = %+v, want the tool_call record attached", card.ToolCalls[0])
	}
	if card.ToolCalls[1].Name != "task_done" || !card.ToolCalls[1].Ok || card.ToolCalls[1].Result != "" {
		t.Errorf("task_done tool call = %+v, want ok with no result", card.ToolCalls[1])
	}

	planCards := vs.Files[1].Tasks[PlanTask]
	if len(planCards) != 1 || planCards[0].Error != "boom" || planCards[0].DurationMs != 9 {
		t.Errorf("plan_task card = %+v, want the llm_error attached", planCards)
	}

	if vs.TokenUsage.TotalPromptTokens != 10 || vs.TokenUsage.TotalCompletionTokens != 4 {
		t.Errorf("token totals = %+v", vs.TokenUsage)
	}
	if vs.TokenUsage.TotalCacheReadTokens != 2 || vs.TokenUsage.TotalCacheWriteTokens != 1 {
		t.Errorf("cache token totals = %+v", vs.TokenUsage)
	}
	if vs.TokenUsage.RequestCount != 1 {
		t.Errorf("RequestCount = %d, want 1 (the errored request has no response)", vs.TokenUsage.RequestCount)
	}
	if len(vs.TokenUsage.FileTokenBreakdown) != 2 {
		t.Fatalf("breakdown = %+v, want one entry per file", vs.TokenUsage.FileTokenBreakdown)
	}
	if vs.TokenUsage.FileTokenBreakdown[0].FilePath != "a.go" {
		t.Errorf("breakdown sorted by tokens: first = %q, want %q", vs.TokenUsage.FileTokenBreakdown[0].FilePath, "a.go")
	}
}

func TestLoadSessionRecordsWithoutMatchingRequestAreDropped(t *testing.T) {
	root := t.TempDir()
	writeSession(t, root, "repo", "s1",
		`{"type":"session_start","timestamp":"2024-01-01T10:00:00Z"}`,
		`{"type":"llm_response","filePath":"ghost.go","taskType":"main_task","content":"orphan"}`,
		`{"type":"tool_call","filePath":"ghost.go","taskType":"main_task","result":"r"}`,
		`{"type":"llm_error","filePath":"ghost.go","taskType":"main_task","error":"e"}`,
	)

	vs, err := LoadSession(root, "repo", "s1")
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}
	if len(vs.Files) != 0 {
		t.Errorf("files = %+v, want none (no llm_request to attach to)", vs.Files)
	}
}
