package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/open-code-review/open-code-review/internal/config/rules"
	"github.com/open-code-review/open-code-review/internal/config/template"
	"github.com/open-code-review/open-code-review/internal/config/toolsconfig"
	"github.com/open-code-review/open-code-review/internal/llm"
	"github.com/open-code-review/open-code-review/internal/model"
	"github.com/open-code-review/open-code-review/internal/stdout"
	"github.com/open-code-review/open-code-review/internal/tool"
)

// staticResolver resolves every path to the same rule text.
type staticResolver struct{ rule string }

func (s staticResolver) Resolve(string) string { return s.rule }

func TestExtFromPath(t *testing.T) {
	a := New(Args{})
	cases := []struct{ in, want string }{
		{"main.go", ".go"},
		{"dir/sub/main.GO", ".go"},
		{"dir.with.dot/file", ""},
		{"Makefile", ""},
		{".gitignore", ""},
		{"archive.tar.gz", ".gz"},
		{"", ""},
	}
	for _, c := range cases {
		if got := a.extFromPath(c.in); got != c.want {
			t.Errorf("extFromPath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFindDiff(t *testing.T) {
	a := New(Args{})
	a.diffs = []model.Diff{
		{OldPath: "old.go", NewPath: "new.go"},
		{OldPath: "same.go", NewPath: "same.go"},
	}

	if got := a.findDiff("new.go"); got == nil || got.NewPath != "new.go" {
		t.Errorf("findDiff(new path) = %+v, want the first diff", got)
	}
	if got := a.findDiff("old.go"); got == nil || got.NewPath != "new.go" {
		t.Errorf("findDiff(old path) = %+v, want the first diff", got)
	}
	if got := a.findDiff("absent.go"); got != nil {
		t.Errorf("findDiff(absent) = %+v, want nil", got)
	}
}

func TestFilesReviewedAndDiffs(t *testing.T) {
	a := New(Args{})
	if a.FilesReviewed() != 0 || len(a.Diffs()) != 0 {
		t.Errorf("fresh agent: FilesReviewed = %d, Diffs = %v", a.FilesReviewed(), a.Diffs())
	}
	if a.ProjectSummary() != "" {
		t.Errorf("ProjectSummary = %q, want empty for diff review", a.ProjectSummary())
	}

	a.diffs = []model.Diff{{NewPath: "a.go"}, {NewPath: "b.go"}}
	if a.FilesReviewed() != 2 {
		t.Errorf("FilesReviewed = %d, want 2", a.FilesReviewed())
	}
	if len(a.Diffs()) != 2 {
		t.Errorf("Diffs length = %d, want 2", len(a.Diffs()))
	}
	if a.Session() == nil {
		t.Error("Session() = nil, want an auto-created session")
	}
}

func TestRecordWarning(t *testing.T) {
	a := New(Args{})
	if len(a.Warnings()) != 0 {
		t.Fatalf("fresh agent has warnings: %+v", a.Warnings())
	}

	a.recordWarning("token_limit", "a.go", "too big")
	warnings := a.Warnings()
	if len(warnings) != 1 {
		t.Fatalf("got %d warnings, want 1", len(warnings))
	}
	if warnings[0].Type != "token_limit" || warnings[0].File != "a.go" || warnings[0].Message != "too big" {
		t.Errorf("warning = %+v, want the recorded values", warnings[0])
	}
	if len(a.ToolCalls()) != 0 {
		t.Errorf("ToolCalls = %v, want empty", a.ToolCalls())
	}
}

func TestResolveSystemRule(t *testing.T) {
	if got := New(Args{}).resolveSystemRule("a.go"); got != "" {
		t.Errorf("resolveSystemRule without resolver = %q, want empty", got)
	}
	a := New(Args{SystemRule: staticResolver{rule: "be strict"}})
	if got := a.resolveSystemRule("a.go"); got != "be strict" {
		t.Errorf("resolveSystemRule = %q, want %q", got, "be strict")
	}
}

func TestBuildFilterCommentsJSON(t *testing.T) {
	got := buildFilterCommentsJSON([]model.LlmComment{
		{Content: "first", ExistingCode: "x := 1"},
		{Content: "second"},
	})

	var items []struct {
		ID           string `json:"id"`
		Content      string `json:"content"`
		ExistingCode string `json:"existing_code"`
	}
	if err := json.Unmarshal([]byte(got), &items); err != nil {
		t.Fatalf("unmarshal %s: %v", got, err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	if items[0].ID != "c-0" || items[1].ID != "c-1" {
		t.Errorf("ids = %q, %q, want c-0, c-1", items[0].ID, items[1].ID)
	}
	if items[0].ExistingCode != "x := 1" || items[1].ExistingCode != "" {
		t.Errorf("existing_code = %q, %q", items[0].ExistingCode, items[1].ExistingCode)
	}

	if got := buildFilterCommentsJSON(nil); got != "[]" {
		t.Errorf("buildFilterCommentsJSON(nil) = %q, want %q", got, "[]")
	}
}

func TestParseFilterResponse(t *testing.T) {
	defer stdout.Quiet()()

	idx := parseFilterResponse("```json\n[\"c-0\", \"c-2\"]\n```", 3)
	if len(idx) != 2 {
		t.Fatalf("indices = %v, want 2 entries", idx)
	}
	if _, ok := idx[0]; !ok {
		t.Error("missing index 0")
	}
	if _, ok := idx[2]; !ok {
		t.Error("missing index 2")
	}

	// Out-of-range and malformed ids are dropped.
	idx = parseFilterResponse(`["c-9", "bogus", "c-1"]`, 2)
	if len(idx) != 1 {
		t.Fatalf("indices = %v, want only c-1", idx)
	}
	if _, ok := idx[1]; !ok {
		t.Errorf("indices = %v, want index 1", idx)
	}

	if got := parseFilterResponse("not json", 3); got != nil {
		t.Errorf("parseFilterResponse(invalid) = %v, want nil", got)
	}
	if got := parseFilterResponse(strings.Repeat("x", 300), 3); got != nil {
		t.Errorf("parseFilterResponse(long invalid) = %v, want nil", got)
	}
	if got := parseFilterResponse("[]", 3); len(got) != 0 {
		t.Errorf("parseFilterResponse(empty array) = %v, want no indices", got)
	}
}

func TestBuildChangeFilesExcept(t *testing.T) {
	a := New(Args{})
	a.diffs = []model.Diff{
		{OldPath: "added.go", NewPath: "added.go", IsNew: true},
		{OldPath: "gone.go", NewPath: "gone.go", IsDeleted: true},
		{OldPath: "before.go", NewPath: "after.go"},
		{OldPath: "plain.go", NewPath: "plain.go"},
		{OldPath: "img.png", NewPath: "img.png", IsBinary: true},
		{OldPath: "self.go", NewPath: "self.go"},
	}

	got := a.buildChangeFilesExcept("self.go")
	for _, want := range []string{"ADDED   added.go", "DELETED   gone.go", "RENAMED   after.go", "MODIFIED   plain.go"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "self.go") {
		t.Errorf("excluded path leaked into output:\n%s", got)
	}
	if strings.Contains(got, "img.png") {
		t.Errorf("binary file listed:\n%s", got)
	}
}

func TestFilterLargeDiffs(t *testing.T) {
	defer stdout.Quiet()()

	diffs := []model.Diff{
		{NewPath: "small.go", Diff: "+ one line"},
		{NewPath: "huge.go", Diff: strings.Repeat("+ padding line\n", 500)},
	}

	// No limit configured: everything is kept.
	noLimit := New(Args{})
	if got := noLimit.filterLargeDiffs(diffs); len(got) != 2 {
		t.Errorf("with MaxTokens 0: kept %d diffs, want 2", len(got))
	}

	a := New(Args{Template: template.Template{MaxTokens: 100}})
	kept := a.filterLargeDiffs(diffs)
	if len(kept) != 1 || kept[0].NewPath != "small.go" {
		t.Errorf("kept = %+v, want only small.go", kept)
	}
}

func TestFilterDiffsAndCountReviewable(t *testing.T) {
	defer stdout.Quiet()()

	a := New(Args{FileFilter: &rules.FileFilter{Exclude: []string{"vendor/**"}}})
	diffs := []model.Diff{
		{OldPath: "a.go", NewPath: "a.go"},
		{OldPath: "vendor/dep.go", NewPath: "vendor/dep.go"},
		{OldPath: "img.png", NewPath: "img.png", IsBinary: true},
		{OldPath: "gone.go", NewPath: "gone.go", IsDeleted: true},
	}

	kept := a.filterDiffs(diffs)
	var keptPaths []string
	for _, d := range kept {
		keptPaths = append(keptPaths, d.NewPath)
	}
	if strings.Join(keptPaths, ",") != "a.go,gone.go" {
		t.Errorf("kept = %v, want [a.go gone.go]", keptPaths)
	}

	// countReviewable additionally drops pure deletions.
	if got := a.countReviewable(diffs); got != 1 {
		t.Errorf("countReviewable = %d, want 1", got)
	}
}

func TestInjectDiffMap(t *testing.T) {
	reg := tool.NewRegistry()
	provider := &tool.FileReadDiffProvider{}
	reg.Register(provider)
	reg.Freeze()

	a := New(Args{Tools: reg})
	a.diffs = []model.Diff{
		{NewPath: "a.go", Diff: "diff-a"},
		{NewPath: "/dev/null", Diff: "deleted"},
	}
	a.injectDiffMap()

	got, err := provider.Execute(t.Context(), map[string]any{"path_array": []any{"a.go"}})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(got, "diff-a") {
		t.Errorf("file_read_diff result = %q, want the injected diff", got)
	}

	got, err = provider.Execute(t.Context(), map[string]any{"path_array": []any{"/dev/null"}})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if strings.Contains(got, "deleted") {
		t.Errorf("result = %q, want /dev/null omitted from the diff map", got)
	}
}

func TestInjectDiffMapWithoutProviderRegistered(t *testing.T) {
	a := New(Args{Tools: tool.NewRegistry()})
	a.diffs = []model.Diff{{NewPath: "a.go", Diff: "d"}}
	a.injectDiffMap() // must not panic when file_read_diff is not registered
}

func TestBuildToolDefs(t *testing.T) {
	defer stdout.Quiet()()

	entries := []toolsconfig.ToolConfigEntry{
		{
			Name:     "file_read",
			PlanTask: true,
			MainTask: true,
			Definition: json.RawMessage(`{"name":"file_read","description":"read a file",
				"parameters":{"type":"object","properties":{"path":{"description":"file path"}},"required":["path"]}}`),
		},
		{
			Name:       "main_only",
			MainTask:   true,
			Definition: json.RawMessage(`{"name":"main_only","description":"main phase only"}`),
		},
		{
			Name:       "broken",
			PlanTask:   true,
			MainTask:   true,
			Definition: json.RawMessage(`"not an object"`),
		},
	}

	planDefs := BuildToolDefs(entries, true)
	if len(planDefs) != 1 || planDefs[0].Function.Name != "file_read" {
		t.Fatalf("plan defs = %+v, want only file_read", planDefs)
	}
	if planDefs[0].Type != "function" {
		t.Errorf("def type = %q, want %q", planDefs[0].Type, "function")
	}

	mainDefs := BuildToolDefs(entries, false)
	if len(mainDefs) != 2 {
		t.Errorf("main defs = %+v, want file_read and main_only", mainDefs)
	}
}

func TestFormatToolDefs(t *testing.T) {
	if got := formatToolDefs(nil); got != "" {
		t.Errorf("formatToolDefs(nil) = %q, want empty", got)
	}

	defs := []llm.ToolDef{
		{Type: "function", Function: llm.FunctionDef{
			Name:        "file_read",
			Description: "read a file",
			Parameters: map[string]any{
				"properties": map[string]any{
					"path":       map[string]any{"description": "file path"},
					"start_line": "not-an-object",
				},
				"required": []any{"path", 42},
			},
		}},
		{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "finish"}},
	}

	got := formatToolDefs(defs)
	for _, want := range []string{
		"### Available Tools",
		"**file_read**: read a file",
		"- path: file path (required)",
		"- start_line",
		"**task_done**: finish",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "start_line: ") {
		t.Errorf("non-object parameter rendered with a description:\n%s", got)
	}
}
