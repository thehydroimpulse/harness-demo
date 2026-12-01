package host_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/host"
)

// TestGludActsForMember calls glud as the person whose market goal a run
// serves, and as the operator for any other run.
func TestGludActsForMember(t *testing.T) {
	server := sdk.NewServer(&sdk.Implementation{Name: "glud", Version: "test"}, nil)
	server.AddTool(&sdk.Tool{Name: "mix", InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "ok"}}}, nil
		})
	mcp := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)
	var mu sync.Mutex
	seen := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.Header.Get("Authorization")+" for "+r.Header.Get("Glud-User")] = true
		mu.Unlock()
		mcp.ServeHTTP(w, r)
	}))
	defer srv.Close()
	glud := &host.Glud{MCP: srv.URL, Client: &http.Client{Transport: host.Authorization{Value: "Bearer op", Base: http.DefaultTransport}}}
	defer glud.Close()
	ctx := context.Background()
	for _, owner := range []harness.PersonID{"u1", ""} {
		if _, err := glud.Call(ctx, harness.ToolCall{Name: "mix", Owner: owner}); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"Bearer op for u1", "Bearer op for "} {
		if !seen[want] {
			t.Errorf("glud saw no request %q: %v", want, seen)
		}
	}
	if len(seen) != 2 {
		t.Errorf("glud saw %v, want only the operator and u1", seen)
	}
}
