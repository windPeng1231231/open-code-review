package telemetry

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Enabled {
		t.Error("Enabled = true, want false by default")
	}
	if cfg.ServiceName != defaultServiceName {
		t.Errorf("ServiceName = %q, want %q", cfg.ServiceName, defaultServiceName)
	}
	if cfg.Exporter != defaultExporter {
		t.Errorf("Exporter = %q, want %q", cfg.Exporter, defaultExporter)
	}
	if cfg.OTLPEndpoint != "" {
		t.Errorf("OTLPEndpoint = %q, want empty", cfg.OTLPEndpoint)
	}
	if cfg.OTLPProtocol != "grpc" {
		t.Errorf("OTLPProtocol = %q, want %q", cfg.OTLPProtocol, "grpc")
	}
	if cfg.ContentLog {
		t.Error("ContentLog = true, want false by default")
	}
}

func TestResolveEnvOverrides(t *testing.T) {
	t.Setenv("OCR_ENABLE_TELEMETRY", "1")
	t.Setenv("OTEL_SERVICE_NAME", "svc")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4317")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf")
	t.Setenv("OCR_CONTENT_LOGGING", "1")

	cfg := DefaultConfig()
	resolveEnv(&cfg)

	if !cfg.Enabled || !cfg.ContentLog {
		t.Errorf("Enabled = %v, ContentLog = %v, want both true", cfg.Enabled, cfg.ContentLog)
	}
	if cfg.ServiceName != "svc" {
		t.Errorf("ServiceName = %q, want %q", cfg.ServiceName, "svc")
	}
	if cfg.Exporter != "otlp" {
		t.Errorf("Exporter = %q, want %q (endpoint implies otlp)", cfg.Exporter, "otlp")
	}
	if cfg.OTLPEndpoint != "localhost:4317" {
		t.Errorf("OTLPEndpoint = %q, want %q", cfg.OTLPEndpoint, "localhost:4317")
	}
	if cfg.OTLPProtocol != "http/protobuf" {
		t.Errorf("OTLPProtocol = %q, want %q", cfg.OTLPProtocol, "http/protobuf")
	}
}

func TestResolveEnvIgnoresNonOneFlags(t *testing.T) {
	t.Setenv("OCR_ENABLE_TELEMETRY", "true")
	t.Setenv("OCR_CONTENT_LOGGING", "yes")

	cfg := DefaultConfig()
	resolveEnv(&cfg)

	if cfg.Enabled {
		t.Error("Enabled = true, want false: only \"1\" enables telemetry")
	}
	if cfg.ContentLog {
		t.Error("ContentLog = true, want false: only \"1\" enables content logging")
	}
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadFromJSONMissingFileIsNoOp(t *testing.T) {
	cfg := DefaultConfig()
	path := filepath.Join(t.TempDir(), "absent.json")
	if err := LoadFromJSON(&cfg, path); err != nil {
		t.Fatalf("LoadFromJSON: %v", err)
	}
	if cfg != DefaultConfig() {
		t.Errorf("config changed for missing file: %+v", cfg)
	}
}

func TestLoadFromJSONMalformedIsIgnored(t *testing.T) {
	cfg := DefaultConfig()
	if err := LoadFromJSON(&cfg, writeConfig(t, "{not json")); err != nil {
		t.Fatalf("LoadFromJSON: %v", err)
	}
	if cfg != DefaultConfig() {
		t.Errorf("config changed for malformed JSON: %+v", cfg)
	}
}

func TestLoadFromJSONNoTelemetrySection(t *testing.T) {
	cfg := DefaultConfig()
	if err := LoadFromJSON(&cfg, writeConfig(t, `{"other":1}`)); err != nil {
		t.Fatalf("LoadFromJSON: %v", err)
	}
	if cfg != DefaultConfig() {
		t.Errorf("config changed without telemetry section: %+v", cfg)
	}
}

func TestLoadFromJSONAppliesSettings(t *testing.T) {
	cfg := DefaultConfig()
	body := `{"telemetry":{"enabled":true,"exporter":"otlp","otlp_endpoint":"collector:4317","content_logging":true}}`
	if err := LoadFromJSON(&cfg, writeConfig(t, body)); err != nil {
		t.Fatalf("LoadFromJSON: %v", err)
	}
	if !cfg.Enabled || !cfg.ContentLog {
		t.Errorf("Enabled = %v, ContentLog = %v, want both true", cfg.Enabled, cfg.ContentLog)
	}
	if cfg.Exporter != "otlp" {
		t.Errorf("Exporter = %q, want %q", cfg.Exporter, "otlp")
	}
	if cfg.OTLPEndpoint != "collector:4317" {
		t.Errorf("OTLPEndpoint = %q, want %q", cfg.OTLPEndpoint, "collector:4317")
	}
}

func TestLoadFromJSONEndpointImpliesOTLPExporter(t *testing.T) {
	cfg := DefaultConfig()
	if err := LoadFromJSON(&cfg, writeConfig(t, `{"telemetry":{"otlp_endpoint":"collector:4317"}}`)); err != nil {
		t.Fatalf("LoadFromJSON: %v", err)
	}
	if cfg.Exporter != "otlp" {
		t.Errorf("Exporter = %q, want %q", cfg.Exporter, "otlp")
	}
}

func TestLoadFromJSONDoesNotOverrideNonDefaultExporter(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Exporter = "otlp"
	cfg.OTLPEndpoint = "env:4317"

	body := `{"telemetry":{"exporter":"console","otlp_endpoint":"json:4317"}}`
	if err := LoadFromJSON(&cfg, writeConfig(t, body)); err != nil {
		t.Fatalf("LoadFromJSON: %v", err)
	}
	if cfg.Exporter != "otlp" {
		t.Errorf("Exporter = %q, want %q (already non-default)", cfg.Exporter, "otlp")
	}
	if cfg.OTLPEndpoint != "env:4317" {
		t.Errorf("OTLPEndpoint = %q, want %q (already set)", cfg.OTLPEndpoint, "env:4317")
	}
}

func TestResolveConfigEnvBeatsJSON(t *testing.T) {
	path := writeConfig(t, `{"telemetry":{"enabled":true,"exporter":"otlp","otlp_endpoint":"json:4317"}}`)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "env:4317")
	t.Setenv("OTEL_SERVICE_NAME", "from-env")

	cfg := ResolveConfig(path)
	if !cfg.Enabled {
		t.Error("Enabled = false, want true from JSON")
	}
	if cfg.OTLPEndpoint != "env:4317" {
		t.Errorf("OTLPEndpoint = %q, want the env value", cfg.OTLPEndpoint)
	}
	if cfg.ServiceName != "from-env" {
		t.Errorf("ServiceName = %q, want %q", cfg.ServiceName, "from-env")
	}
}

func TestResolveConfigEmptyPathUsesDefaultsAndEnv(t *testing.T) {
	t.Setenv("OCR_ENABLE_TELEMETRY", "1")
	cfg := ResolveConfig("")
	if !cfg.Enabled {
		t.Error("Enabled = false, want true from env")
	}
	if cfg.Exporter != defaultExporter {
		t.Errorf("Exporter = %q, want %q", cfg.Exporter, defaultExporter)
	}
}

func TestHomeConfigPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("home dir resolution differs on windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got, want := HomeConfigPath(), filepath.Join(home, ".opencodereview", "config.json"); got != want {
		t.Errorf("HomeConfigPath() = %q, want %q", got, want)
	}
}
