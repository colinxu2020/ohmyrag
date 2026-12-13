package mcp

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"ragflow/internal/permission"
)

type recordingTools struct {
	q, doc, chunk string
	limit         int
}

func (r *recordingTools) Search(ctx context.Context, query string, n int) (string, error) {
	if _, ok := permission.PrincipalsFromContext(ctx); !ok {
		return "", permission.ErrPermissionDenied
	}
	r.q, r.limit = query, n
	return "search-result", nil
}
func (r *recordingTools) OpenCitation(ctx context.Context, d, c string) (string, error) {
	r.doc, r.chunk = d, c
	return "passage", nil
}

func TestEmployeeDiscoveryAndTools(t *testing.T) {
	calls := &recordingTools{}
	h := NewIdentityHandler(func(ctx context.Context, _ string) (context.Context, error) {
		return permission.WithPrincipals(permission.WithIdentity(ctx, "employee", "company"), permission.Principals{EmployeeID: "employee"}), nil
	}, func() Connector {
		sc := NewServiceConnector(func(context.Context, int, int, string, bool) ([]map[string]any, int64, error) {
			t.Error("employee discovery must never read the catalog")
			return nil, 0, nil
		}, nil)
		sc.Employee = calls
		return sc
	}, Options{JSONResponse: true, StreamableHTTP: true})
	defer h.Close()
	hs := httptest.NewServer(h)
	defer hs.Close()
	session := clientSession(t, hs.URL, "json", "user")
	list, err := session.ListTools(t.Context(), nil)
	if err != nil || len(list.Tools) != 2 {
		t.Fatalf("discovery: %+v %v", list, err)
	}
	for _, tool := range list.Tools {
		if !strings.HasPrefix(tool.Name, "kb_") {
			t.Fatalf("unexpected tool: %s", tool.Name)
		}
	}
	call := func(name string, args map[string]any, allowed bool) {
		t.Helper()
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
		if (err == nil && result != nil && !result.IsError) != allowed {
			t.Fatalf("call %s: %+v %v", name, result, err)
		}
	}
	call("kb_search", map[string]any{"query": " hello "}, true)
	call("kb_open_citation", map[string]any{"document_id": "doc", "chunk_id": "chunk"}, true)
	call("kb_search", map[string]any{"query": "bad", "limit": 21}, false)
	call("kb_search", map[string]any{"query": "bad", "provider": "openai"}, false)
	call("kb_search", map[string]any{"query": "bad", "dataset_ids": []string{"a"}}, false)
	call("ragflow_list_datasets", map[string]any{}, false)
	if calls.q != "hello" || calls.limit != 5 || calls.doc != "doc" || calls.chunk != "chunk" {
		t.Fatalf("unexpected arguments: %+v", calls)
	}
}
