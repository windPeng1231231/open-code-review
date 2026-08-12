package toolsconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadEmbeddedDefaults(t *testing.T) {
	tools, err := Load("")
	if err != nil {
		t.Fatalf("Load(\"\"): %v", err)
	}
	if len(tools) == 0 {
		t.Fatal("embedded tools.json produced no entries")
	}
	for _, tl := range tools {
		if tl.Name == "" {
			t.Error("tool entry with empty name")
		}
		if len(tl.Definition) == 0 {
			t.Errorf("tool %q has empty definition", tl.Name)
		}
		if !json.Valid(tl.Definition) {
			t.Errorf("tool %q has invalid JSON definition", tl.Name)
		}
	}
}

func TestLoadFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	content := `[{"name":"file_read","plan_task":true,"main_task":false,"definition":{"type":"function"}}]`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	tools, err := Load(path)
	if err != nil {
		t.Fatalf("Load(%q): %v", path, err)
	}
	if len(tools) != 1 {
		t.Fatalf("got %d tools, want 1", len(tools))
	}
	if tools[0].Name != "file_read" || !tools[0].PlanTask || tools[0].MainTask {
		t.Errorf("unexpected entry: %+v", tools[0])
	}
}

func TestLoadMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.json")
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for missing file")
	}
	if !strings.Contains(err.Error(), "read tools file") {
		t.Errorf("error = %v, want it to mention %q", err, "read tools file")
	}
}

func TestLoadMalformedJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for malformed JSON")
	}
	if !strings.Contains(err.Error(), "unmarshal tools file") {
		t.Errorf("error = %v, want it to mention %q", err, "unmarshal tools file")
	}
}

func TestToolDefsByPhase(t *testing.T) {
	def := json.RawMessage(`{"type":"function"}`)
	cases := []struct {
		name     string
		entry    ToolConfigEntry
		planOnly bool
		wantOK   bool
	}{
		{"plan phase, plan tool", ToolConfigEntry{PlanTask: true, Definition: def}, true, true},
		{"plan phase, main-only tool", ToolConfigEntry{MainTask: true, Definition: def}, true, false},
		{"main phase, main tool", ToolConfigEntry{MainTask: true, Definition: def}, false, true},
		{"main phase, plan-only tool", ToolConfigEntry{PlanTask: true, Definition: def}, false, false},
		{"neither phase", ToolConfigEntry{Definition: def}, true, false},
		{"both phases, main", ToolConfigEntry{PlanTask: true, MainTask: true, Definition: def}, false, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := c.entry.ToolDefsByPhase(c.planOnly)
			if ok != c.wantOK {
				t.Fatalf("ok = %v, want %v", ok, c.wantOK)
			}
			if c.wantOK && string(got) != string(def) {
				t.Errorf("definition = %s, want %s", got, def)
			}
			if !c.wantOK && got != nil {
				t.Errorf("definition = %s, want nil", got)
			}
		})
	}
}
