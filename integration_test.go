//go:build integration

// End-to-end test against a real Odoo instance. Spawns the compiled
// binary, drives it via the mcp-go stdio client, and exercises a few
// read tools. Requires ODOO_URL/ODOO_DB/ODOO_LOGIN/ODOO_API_KEY in the
// environment.
//
// Run:
//   ODOO_URL=https://... ODOO_DB=... ODOO_LOGIN=... ODOO_API_KEY=... \
//     go test -tags integration -run TestE2E -timeout 60s
package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
)

func envOrSkip(t *testing.T) []string {
	t.Helper()
	keys := []string{"ODOO_URL", "ODOO_DB", "ODOO_LOGIN", "ODOO_API_KEY"}
	env := []string{}
	for _, k := range keys {
		v := os.Getenv(k)
		if v == "" {
			t.Skipf("integration test needs %s in env", k)
		}
		env = append(env, k+"="+v)
	}
	return env
}

func buildBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "odoo-mcp")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("build: %v", err)
	}
	return bin
}

func TestE2E(t *testing.T) {
	env := envOrSkip(t)
	bin := buildBinary(t)

	c, err := client.NewStdioMCPClient(bin, env)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "odoo-mcp-test", Version: "0.0.0"}
	if _, err := c.Initialize(ctx, initReq); err != nil {
		t.Fatalf("initialize: %v", err)
	}

	tools, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	wantTools := map[string]bool{
		"odoo_version": false, "odoo_search_read": false, "odoo_read": false,
		"odoo_search": false, "odoo_search_count": false, "odoo_fields_get": false,
		"odoo_name_search": false, "odoo_list_models": false, "odoo_describe": false,
	}
	for _, tl := range tools.Tools {
		if _, ok := wantTools[tl.Name]; ok {
			wantTools[tl.Name] = true
		}
	}
	for name, found := range wantTools {
		if !found {
			t.Errorf("expected tool %q not registered", name)
		}
	}

	// 1) odoo_version — basic sanity
	{
		req := mcp.CallToolRequest{}
		req.Params.Name = "odoo_version"
		res, err := c.CallTool(ctx, req)
		if err != nil {
			t.Fatalf("odoo_version: %v", err)
		}
		text := firstText(res)
		if !strings.Contains(text, "server_version") {
			t.Fatalf("odoo_version missing server_version: %s", text)
		}
	}

	// 2) odoo_search_count on res.partner — should return a non-negative int
	{
		req := mcp.CallToolRequest{}
		req.Params.Name = "odoo_search_count"
		req.Params.Arguments = map[string]any{"model": "res.partner"}
		res, err := c.CallTool(ctx, req)
		if err != nil {
			t.Fatalf("odoo_search_count: %v", err)
		}
		text := strings.TrimSpace(firstText(res))
		var n int
		if err := json.Unmarshal([]byte(text), &n); err != nil {
			t.Fatalf("expected int, got %q (%v)", text, err)
		}
		if n < 0 {
			t.Fatalf("count negative: %d", n)
		}
	}

	// 3) odoo_search_read with a domain + fields
	{
		req := mcp.CallToolRequest{}
		req.Params.Name = "odoo_search_read"
		req.Params.Arguments = map[string]any{
			"model":  "res.users",
			"domain": `[["id","=",2]]`,
			"fields": "id,login,name",
			"limit":  1,
		}
		res, err := c.CallTool(ctx, req)
		if err != nil {
			t.Fatalf("odoo_search_read: %v", err)
		}
		text := firstText(res)
		if !strings.Contains(text, `"id"`) || !strings.Contains(text, `"login"`) {
			t.Fatalf("unexpected search_read result: %s", text)
		}
	}

	// 4) odoo_fields_get on a small standard model
	{
		req := mcp.CallToolRequest{}
		req.Params.Name = "odoo_fields_get"
		req.Params.Arguments = map[string]any{
			"model":  "res.country",
			"fields": "name,code",
		}
		res, err := c.CallTool(ctx, req)
		if err != nil {
			t.Fatalf("odoo_fields_get: %v", err)
		}
		text := firstText(res)
		if !strings.Contains(text, `"code"`) {
			t.Fatalf("fields_get missing 'code': %s", text)
		}
	}
}

func firstText(res *mcp.CallToolResult) string {
	if res == nil {
		return ""
	}
	for _, c := range res.Content {
		if t, ok := c.(mcp.TextContent); ok {
			return t.Text
		}
	}
	return ""
}
