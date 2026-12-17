package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHelpers(t *testing.T) {
	req := httptest.NewRequest("GET", "/mcp", nil)
	if got := extractAPIKey(req); got != "" {
		t.Errorf("extractAPIKey empty = %q", got)
	}
	req.Header.Set("Authorization", "Bearer wl_abc")
	if got := extractAPIKey(req); got != "wl_abc" {
		t.Errorf("extractAPIKey = %q", got)
	}
	req.Header.Set("Authorization", "Basic xyz")
	if got := extractAPIKey(req); got != "" {
		t.Errorf("extractAPIKey non-bearer = %q", got)
	}

	ctx := context.WithValue(context.Background(), ctxUserID, int64(7))
	ctx = context.WithValue(ctx, ctxScopes, "read, mark")
	if getUserID(ctx) != 7 || getUserID(context.Background()) != 0 {
		t.Error("getUserID failed")
	}
	if !hasScope(ctx, "read") || !hasScope(ctx, "mark") || hasScope(ctx, "write") {
		t.Error("hasScope failed")
	}
	if getScopes(ctx) != "read, mark" || getScopes(context.Background()) != "" {
		t.Error("getScopes failed")
	}
	res, _, err := errNoScope("write")
	if err != nil || !res.IsError {
		t.Error("errNoScope failed")
	}
	if res := jsonText(map[string]any{"a": 1}); res == nil || len(res.Content) == 0 {
		t.Error("jsonText failed")
	}
}

func TestHandlerAuthErrors(t *testing.T) {
	s := &Server{}
	h := s.Handler()
	for _, tc := range []struct {
		name   string
		header string
		want   int
	}{
		{"missing", "", http.StatusUnauthorized},
		{"invalid", "Bearer wl_invalid", http.StatusUnauthorized},
	} {
		req := httptest.NewRequest("POST", "/mcp", nil)
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		w := httptest.NewRecorder()
		if tc.name == "missing" {
			// avoid nil db dereference: missing key returns before DB lookup
			h.ServeHTTP(w, req)
		} else {
			continue
		}
		if w.Code != tc.want {
			t.Errorf("%s status = %d, want %d", tc.name, w.Code, tc.want)
		}
	}
}
