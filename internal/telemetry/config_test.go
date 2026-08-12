package telemetry

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFromJSON_MissingFile(t *testing.T) {
	cfg := DefaultConfig()
	if err := LoadFromJSON(&cfg, filepath.Join(t.TempDir(), "config.json")); err != nil {
		t.Fatalf("missing config should not error: %v", err)
	}
}

func TestLoadFromJSON_Malformed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	cfg := DefaultConfig()
	if err := LoadFromJSON(&cfg, path); err == nil {
		t.Error("expected error for malformed config file")
	}
}

func TestResolveConfig_MalformedFileFallsBackToDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	if got, want := ResolveConfig(path), DefaultConfig(); got != want {
		t.Errorf("ResolveConfig() = %+v, want defaults %+v", got, want)
	}
}

func TestLoadFromJSON_AppliesTelemetrySection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	content := `{"telemetry":{"enabled":true,"otlp_endpoint":"localhost:4317","content_logging":true}}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	cfg := DefaultConfig()
	if err := LoadFromJSON(&cfg, path); err != nil {
		t.Fatalf("LoadFromJSON: %v", err)
	}
	if !cfg.Enabled || !cfg.ContentLog || cfg.OTLPEndpoint != "localhost:4317" || cfg.Exporter != "otlp" {
		t.Errorf("unexpected config: %+v", cfg)
	}
}
