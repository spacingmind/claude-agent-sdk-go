package claudecode

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestClient_QuerySyntheticWireShape(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	c, err := New(t.TempDir(), fakeCLIEnvOpts(t, "capture_stdin", "CLAUDECODE_FAKE_MAX_LINES=1")...)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	defer func() { _ = c.Close() }()

	if err := c.Query(ctx, "ordinary"); err != nil {
		t.Fatalf("Query() error = %v", err)
	}

	if err := c.QuerySynthetic(ctx, "synthetic"); err != nil {
		t.Fatalf("QuerySynthetic() error = %v", err)
	}

	if err := c.QuerySyntheticWithSession(ctx, "session synthetic", "session-123"); err != nil {
		t.Fatalf("QuerySyntheticWithSession() error = %v", err)
	}

	// The harness dumps recorded lines after one control request.
	if err := c.Interrupt(ctx); err != nil {
		t.Fatalf("Interrupt() error = %v", err)
	}

	var captured []string

	select {
	case msg, ok := <-c.ReceiveResponse(ctx):
		res, isResult := msg.(ResultMessage)

		if !ok || !isResult {
			t.Fatalf("expected captured result, got %#v", msg)
		}

		if err := json.Unmarshal([]byte(res.Result), &captured); err != nil {
			t.Fatalf("unmarshal captured stdin: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	if len(captured) != 4 {
		t.Fatalf("captured %d lines, want three user turns and interrupt", len(captured))
	}

	tests := []struct {
		name string
		want string
	}{
		{"Query", `{"type":"user","message":{"role":"user","content":"ordinary"}}`},
		{"QuerySynthetic", `{"type":"user","isSynthetic":true,"message":{"role":"user","content":"synthetic"}}`},
		{"QuerySyntheticWithSession", `{"type":"user","isSynthetic":true,"session_id":"session-123","message":{"role":"user","content":"session synthetic"}}`},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonEqual(t, captured[i], tt.want)
		})
	}
}
