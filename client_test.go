package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthenticateAndCacheUID(t *testing.T) {
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/jsonrpc", func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		var req rpcReq
		_ = json.Unmarshal(body, &req)
		switch req.Params["service"] {
		case "common":
			_ = json.NewEncoder(w).Encode(rpcResp{Result: json.RawMessage(`42`)})
		case "object":
			_ = json.NewEncoder(w).Encode(rpcResp{Result: json.RawMessage(`[{"id":1,"name":"x"}]`)})
		default:
			t.Fatalf("unexpected service %v", req.Params["service"])
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient(srv.URL, "db", "u", "k")

	if uid, err := c.authenticate(context.Background()); err != nil || uid != 42 {
		t.Fatalf("authenticate: uid=%d err=%v", uid, err)
	}
	if uid, err := c.authenticate(context.Background()); err != nil || uid != 42 {
		t.Fatalf("second authenticate should be cached: uid=%d err=%v", uid, err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 login call (cached), got %d", calls)
	}

	raw, err := c.ExecuteKw(context.Background(), "res.partner", "search_read",
		[]any{[]any{}}, map[string]any{"limit": 5})
	if err != nil {
		t.Fatalf("ExecuteKw: %v", err)
	}
	if !strings.Contains(string(raw), `"id":1`) {
		t.Fatalf("unexpected result: %s", string(raw))
	}
}

func TestAuthenticateZeroUIDFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(rpcResp{Result: json.RawMessage(`false`)})
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "db", "u", "k")
	if _, err := c.authenticate(context.Background()); err == nil {
		t.Fatalf("expected auth error on uid=0")
	}
}

func TestRPCErrorPropagation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/jsonrpc", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req rpcReq
		_ = json.Unmarshal(body, &req)
		if req.Params["service"] == "common" {
			_ = json.NewEncoder(w).Encode(rpcResp{Result: json.RawMessage(`7`)})
			return
		}
		_ = json.NewEncoder(w).Encode(rpcResp{Error: &rpcErr{Code: 200, Message: "Invalid field 'foo'"}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient(srv.URL, "db", "u", "k")
	_, err := c.ExecuteKw(context.Background(), "res.partner", "search_read", []any{[]any{}}, nil)
	if err == nil || !strings.Contains(err.Error(), "Invalid field") {
		t.Fatalf("expected RPC error to surface; got: %v", err)
	}
}

func TestVersionInfoHitsCorrectEndpoint(t *testing.T) {
	hit := false
	mux := http.NewServeMux()
	mux.HandleFunc("/web/webclient/version_info", func(w http.ResponseWriter, _ *http.Request) {
		hit = true
		_ = json.NewEncoder(w).Encode(rpcResp{Result: json.RawMessage(`{"server_version":"18.0+e"}`)})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient(srv.URL, "db", "u", "k")
	raw, err := c.VersionInfo(context.Background())
	if err != nil {
		t.Fatalf("VersionInfo: %v", err)
	}
	if !hit {
		t.Fatalf("/web/webclient/version_info was not called")
	}
	if !strings.Contains(string(raw), "18.0") {
		t.Fatalf("unexpected version body: %s", string(raw))
	}
}
