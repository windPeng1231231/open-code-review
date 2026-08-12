package viewer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveUnderRootRejectsEscapes(t *testing.T) {
	root := t.TempDir()

	got, err := resolveUnderRoot(root, "repo", "session.jsonl")
	if err != nil {
		t.Fatalf("resolveUnderRoot(valid) error: %v", err)
	}
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	if want := filepath.Join(canonicalRoot, "repo", "session.jsonl"); got != want {
		t.Errorf("resolveUnderRoot = %q, want %q", got, want)
	}

	for _, elems := range [][]string{
		{".."},
		{"..", "sessions.jsonl"},
		{"repo/../.."},
		{`repo\..\..`},
		{""},
		{"/etc"},
	} {
		if _, err := resolveUnderRoot(root, elems...); err == nil {
			t.Errorf("resolveUnderRoot(%q) = nil error, want error", elems)
		}
	}
}

func TestLoadSessionRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(filepath.Dir(root), "outside.jsonl")
	if err := os.WriteFile(outside, []byte("{}\n"), 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	t.Cleanup(func() { os.Remove(outside) })

	if _, err := LoadSession(root, "..", filepath.Base(root)+"/../outside"); err == nil {
		t.Error("LoadSession with traversal = nil error, want error")
	}
	if _, err := ListSessions(root, ".."); err == nil {
		t.Error("ListSessions with traversal = nil error, want error")
	}
}

func TestIsLoopbackBind(t *testing.T) {
	loopback := []string{"localhost:5483", "127.0.0.1:5483", "127.0.0.2:80", "[::1]:5483"}
	for _, addr := range loopback {
		if !isLoopbackBind(addr) {
			t.Errorf("isLoopbackBind(%q) = false, want true", addr)
		}
	}
	exposed := []string{"", ":3000", "0.0.0.0:5483", "[::]:5483", "192.168.1.10:5483", "example.com:80"}
	for _, addr := range exposed {
		if isLoopbackBind(addr) {
			t.Errorf("isLoopbackBind(%q) = true, want false", addr)
		}
	}
}
