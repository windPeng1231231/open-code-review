package suggestdiff

import (
	"strings"
	"testing"
)

func render(lines []DiffLine) string {
	var sb strings.Builder
	for _, l := range lines {
		switch l.Type {
		case DiffAdded:
			sb.WriteString("+")
		case DiffDeleted:
			sb.WriteString("-")
		default:
			sb.WriteString(" ")
		}
		sb.WriteString(l.Content)
		sb.WriteString("\n")
	}
	return sb.String()
}

func TestComputeLineDiffEmptyInput(t *testing.T) {
	if got := ComputeLineDiff(nil, nil); got != nil {
		t.Errorf("ComputeLineDiff(nil, nil) = %v, want nil", got)
	}
	if got := ComputeLineDiff([]string{}, []string{}); got != nil {
		t.Errorf("ComputeLineDiff(empty, empty) = %v, want nil", got)
	}
}

func TestComputeLineDiffAllAddedAllDeleted(t *testing.T) {
	added := ComputeLineDiff(nil, []string{"a", "b"})
	if got, want := render(added), "+a\n+b\n"; got != want {
		t.Errorf("all-added diff =\n%q\nwant\n%q", got, want)
	}

	deleted := ComputeLineDiff([]string{"a", "b"}, nil)
	if got, want := render(deleted), "-a\n-b\n"; got != want {
		t.Errorf("all-deleted diff =\n%q\nwant\n%q", got, want)
	}
}

func TestComputeLineDiffIdenticalLinesAreContext(t *testing.T) {
	lines := ComputeLineDiff([]string{"x", "y"}, []string{"x", "y"})
	if got, want := render(lines), " x\n y\n"; got != want {
		t.Errorf("identical diff =\n%q\nwant\n%q", got, want)
	}
}

func TestComputeLineDiffIgnoresWhitespaceAndCase(t *testing.T) {
	lines := ComputeLineDiff([]string{"  Foo()  "}, []string{"foo()"})
	if len(lines) != 1 || lines[0].Type != DiffContext {
		t.Fatalf("expected single context line, got %s", render(lines))
	}
	// Context lines keep the original (old) text.
	if lines[0].Content != "  Foo()  " {
		t.Errorf("context content = %q, want the old line verbatim", lines[0].Content)
	}
}

func TestComputeLineDiffMixedChanges(t *testing.T) {
	old := []string{"keep", "drop", "tail"}
	new := []string{"keep", "insert", "tail"}

	got := render(ComputeLineDiff(old, new))
	if !strings.Contains(got, " keep\n") || !strings.Contains(got, " tail\n") {
		t.Errorf("diff should keep common lines as context:\n%s", got)
	}
	if !strings.Contains(got, "-drop\n") {
		t.Errorf("diff missing deletion of %q:\n%s", "drop", got)
	}
	if !strings.Contains(got, "+insert\n") {
		t.Errorf("diff missing addition of %q:\n%s", "insert", got)
	}
}

func TestComputeLineDiffPreservesLineOrder(t *testing.T) {
	lines := ComputeLineDiff([]string{"a", "b", "c"}, []string{"a", "c"})
	if got, want := render(lines), " a\n-b\n c\n"; got != want {
		t.Errorf("diff =\n%q\nwant\n%q", got, want)
	}
}

func TestMaxHelper(t *testing.T) {
	if got := max(2, 5); got != 5 {
		t.Errorf("max(2, 5) = %d, want 5", got)
	}
	if got := max(5, 2); got != 5 {
		t.Errorf("max(5, 2) = %d, want 5", got)
	}
	if got := max(-1, -1); got != -1 {
		t.Errorf("max(-1, -1) = %d, want -1", got)
	}
}
