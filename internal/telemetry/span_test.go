package telemetry

import (
	"context"
	"errors"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

func TestStartSpanIsNoOpWhenDisabled(t *testing.T) {
	if IsEnabled() {
		t.Skip("telemetry initialized by another test")
	}
	ctx := context.Background()

	gotCtx, span := StartSpan(ctx, "review.file")
	if gotCtx != ctx {
		t.Error("StartSpan returned a new context while disabled, want the original")
	}
	if span.SpanContext().IsValid() {
		t.Error("StartSpan returned a recording span while disabled, want a no-op span")
	}
	EndSpan(span, errors.New("boom")) // must not panic on a no-op span

	_, toolSpan := StartToolSpan(ctx, "file_read")
	RecordToolResult(toolSpan, "file_read", 5, nil)
	RecordToolResult(toolSpan, "file_read", 5, errors.New("boom"))
	toolSpan.End()
}

func TestSetAttrAndRecordToolResultTolerateNilSpan(t *testing.T) {
	SetAttr(nil, "k", "v")
	RecordToolResult(nil, "file_read", 1, errors.New("boom"))
}

func TestSetAttrCoversSupportedTypes(t *testing.T) {
	span := &recordingSpan{}
	SetAttr(span, "str", "s")
	SetAttr(span, "int", 1)
	SetAttr(span, "int64", int64(2))
	SetAttr(span, "bool", true)
	SetAttr(span, "float", 1.5)
	SetAttr(span, "other", []string{"unsupported"})

	if len(span.attrs) != 6 {
		t.Fatalf("recorded %d attributes, want 6", len(span.attrs))
	}
	byKey := make(map[string]attribute.Value, len(span.attrs))
	for _, kv := range span.attrs {
		byKey[string(kv.Key)] = kv.Value
	}
	if byKey["str"].AsString() != "s" {
		t.Errorf("str = %v, want %q", byKey["str"].AsString(), "s")
	}
	if byKey["int"].AsInt64() != 1 || byKey["int64"].AsInt64() != 2 {
		t.Errorf("int attrs = %v, %v, want 1, 2", byKey["int"], byKey["int64"])
	}
	if !byKey["bool"].AsBool() {
		t.Error("bool = false, want true")
	}
	if byKey["float"].AsFloat64() != 1.5 {
		t.Errorf("float = %v, want 1.5", byKey["float"])
	}
	if byKey["other"].AsString() != "" {
		t.Errorf("unsupported type = %q, want empty string", byKey["other"].AsString())
	}
}

func TestAnyToAttr(t *testing.T) {
	if got := AnyToAttr("k", "v"); got.Value.AsString() != "v" {
		t.Errorf("string attr = %v, want %q", got.Value, "v")
	}
	if got := AnyToAttr("k", 3); got.Value.AsInt64() != 3 {
		t.Errorf("int attr = %v, want 3", got.Value)
	}
	if got := AnyToAttr("k", int64(4)); got.Value.AsInt64() != 4 {
		t.Errorf("int64 attr = %v, want 4", got.Value)
	}
	if got := AnyToAttr("k", true); !got.Value.AsBool() {
		t.Errorf("bool attr = %v, want true", got.Value)
	}
	if got := AnyToAttr("k", 2.5); got.Value.AsFloat64() != 2.5 {
		t.Errorf("float attr = %v, want 2.5", got.Value)
	}
	if got := AnyToAttr("k", []int{1, 2}); got.Value.AsString() != "[1 2]" {
		t.Errorf("fallback attr = %q, want %q", got.Value.AsString(), "[1 2]")
	}
}

func TestShutdownWithoutProvidersIsNoOp(t *testing.T) {
	if len(shutdownFuncs) != 0 {
		t.Skip("providers initialized by another test")
	}
	if err := Shutdown(context.Background()); err != nil {
		t.Errorf("Shutdown() = %v, want nil", err)
	}
	ShutdownWithTimeout(context.Background(), 0)
}

// recordingSpan is a no-op span that captures SetAttributes calls.
type recordingSpan struct {
	trace.Span
	attrs []attribute.KeyValue
}

func (s *recordingSpan) SetAttributes(kv ...attribute.KeyValue) {
	s.attrs = append(s.attrs, kv...)
}
