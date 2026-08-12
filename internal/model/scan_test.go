package model

import "testing"

func TestScanItemAsDiffNil(t *testing.T) {
	var s *ScanItem
	if got := s.AsDiff(); got != nil {
		t.Errorf("(*ScanItem)(nil).AsDiff() = %+v, want nil", got)
	}
}

func TestScanItemAsDiff(t *testing.T) {
	s := &ScanItem{
		Path:      "pkg/main.go",
		Content:   "package main\n",
		IsBinary:  true,
		LineCount: 7,
	}

	d := s.AsDiff()
	if d == nil {
		t.Fatal("AsDiff() = nil, want a Diff")
	}
	if d.OldPath != s.Path || d.NewPath != s.Path {
		t.Errorf("paths = (%q, %q), want both %q", d.OldPath, d.NewPath, s.Path)
	}
	if d.NewFileContent != s.Content {
		t.Errorf("NewFileContent = %q, want %q", d.NewFileContent, s.Content)
	}
	if d.Diff != "" {
		t.Errorf("Diff = %q, want empty (scan mode has no unified diff)", d.Diff)
	}
	if !d.IsBinary {
		t.Error("IsBinary = false, want true")
	}
	if d.Insertions != int64(s.LineCount) {
		t.Errorf("Insertions = %d, want %d", d.Insertions, s.LineCount)
	}
	if d.Deletions != 0 || d.IsNew || d.IsDeleted || d.IsRenamed {
		t.Errorf("unexpected non-zero change flags: %+v", d)
	}
}
